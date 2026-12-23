import { createCounter, createHistogram, currentTrace } from '@featuretrace/sdk';
import { BadRequestException, ConflictException, Injectable, Logger, NotFoundException } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { Cache, PRODUCER, query, step, userId } from '@shop/kit';
import { Repository } from 'typeorm';
import { Order, OrderLine, OrderStatus } from './order.entity';
import { PromoRefused, discountOf } from './pricing';
import { Card, Reservation, ShopClient } from './shop.client';

export interface CheckoutInput {
  email?: string;
  items?: { sku?: string; qty?: number }[];
  /** One book, without items. */
  sku?: string;
  qty?: number;
  promo?: string;
  card?: Card;
}

export interface StatusInput {
  status?: string;
  carrier?: string;
  tracking?: string;
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const MAX_LINES = 10;
const QUEUE = 'orders.paid';
const QUEUE_KEEPS = 5000;
const PROGRESS: OrderStatus[] = ['picked', 'shipped', 'delayed'];

// Counted for every order, whatever the agent keeps of its traces. Labels are
// short lists of values: a sku or an order id would make a series of each.
const ordersPlaced = createCounter('orders.placed', {
  unit: '{order}',
  description: 'Orders paid and stored, by the tier of who bought: gold, standard or guest.',
});
const revenue = createCounter('orders.revenue', { unit: 'USD', description: 'What paid orders add up to, by tier.' });
const discounts = createCounter('orders.discounts', { unit: 'USD', description: 'What promo codes took off, by code.' });
const orderValue = createHistogram('orders.value', {
  unit: 'USD',
  description: 'What one order is worth.',
  buckets: [10, 15, 20, 30, 45, 60, 90, 150, 250],
});
const refunds = createCounter('orders.refunds', { unit: '{order}', description: 'Orders given back.' });
const checkoutFailures = createCounter('checkout.failures', {
  unit: '{checkout}',
  description: 'Checkouts that ended without an order, by the step that stopped them.',
});

type Step = 'price' | 'promo' | 'stock' | 'payment' | 'order';

async function counted<T>(name: Step, work: Promise<T>): Promise<T> {
  try {
    return await work;
  } catch (err) {
    checkoutFailures.add(1, { step: err instanceof PromoRefused ? 'promo' : name });
    throw err;
  }
}

@Injectable()
export class OrdersService {
  private readonly logger = new Logger(OrdersService.name);

  constructor(
    @InjectRepository(Order) private readonly orders: Repository<Order>,
    private readonly shop: ShopClient,
    private readonly cache: Cache,
  ) {}

  list(email?: string): Promise<Order[]> {
    const where = email ? { email: email.trim().toLowerCase() } : {};
    return query('SELECT orders', () => this.orders.find({ where, order: { createdAt: 'DESC' }, take: 20 }));
  }

  async one(id: string): Promise<Order> {
    const order = await query('SELECT order', () => this.orders.findOneBy({ id }));
    if (!order) throw new NotFoundException('no such order');
    return order;
  }

  async checkout(input: CheckoutInput, from: { session?: string; cart?: string }): Promise<Order> {
    const items = (input.items ?? [{ sku: input.sku, qty: input.qty ?? 1 }]).map((item) => ({
      sku: item.sku?.trim() ?? '',
      qty: item.qty ?? 1,
    }));
    const wrong = items.some((item) => !item.sku || !Number.isInteger(item.qty) || item.qty < 1 || item.qty > 5);
    const shopper = await this.shop.shopper(from.session);
    const email = (shopper?.email ?? input.email ?? '').trim().toLowerCase();
    if (!EMAIL.test(email) || items.length === 0 || items.length > MAX_LINES || wrong) {
      this.logger.warn({ message: 'invalid checkout', lines: items.length });
      throw new BadRequestException(`an email, and 1 to ${MAX_LINES} books with a quantity from 1 to 5, are required`);
    }

    // customer.tier is what the agent's policy looks at: every trace of a
    // gold reader is kept. user.id is a hash, so FeatureTrace can count the
    // readers an error touched without knowing who they are.
    const tier = shopper?.tier ?? 'guest';
    this.logger.log({ message: 'checkout started', 'user.id': userId(email), 'customer.tier': tier, lines: items.length });

    const { lines, discount, totalCents } = await counted('price', this.price(items, input.promo, tier));
    const reservations = await counted('stock', this.reserve(items));
    try {
      const charge = await counted(
        'payment',
        step('pay', { feature: 'checkout.payment' }, () =>
          this.shop.charge({
            amountCents: totalCents,
            discountCents: discount?.cents ?? 0,
            lines: lines.length,
            orderRef: reservations[0].id,
            tier,
            card: input.card ?? {},
          }),
        ),
      );
      const order = await counted(
        'order',
        query('INSERT order', () =>
          this.orders.save(
            this.orders.create({
              email,
              sku: lines[0].sku,
              title: lines.length === 1 ? lines[0].title : `${lines[0].title} and ${lines.length - 1} more`,
              qty: lines.reduce((sum, line) => sum + line.qty, 0),
              lines,
              totalCents,
              discountCents: discount?.cents ?? 0,
              promo: discount?.promo ?? null,
              tier,
              chargeId: charge.id,
              status: 'paid',
            }),
          ),
        ),
      );
      ordersPlaced.add(1, { tier });
      revenue.add(totalCents / 100, { tier });
      orderValue.record(totalCents / 100);
      if (discount) discounts.add(discount.cents / 100, { promo: discount.promo });
      this.logger.log({ message: 'order paid', order_id: order.id, charge_id: charge.id, total_cents: totalCents, lines: lines.length });
      await Promise.all([this.announce(order), this.shop.emptyCart(from.cart)]);
      return order;
    } catch (err) {
      await this.release(reservations);
      throw err;
    }
  }

  async refund(id: string): Promise<Order> {
    const order = await this.one(id);
    if (order.status === 'refunded') throw new ConflictException('already refunded');
    if (!order.chargeId) throw new ConflictException('this order was made before refunds existed');
    await this.shop.refund(order.chargeId, order.totalCents);
    order.status = 'refunded';
    await query('UPDATE order', () => this.orders.update({ id }, { status: 'refunded' }));
    refunds.add(1);
    this.logger.log({ message: 'order refunded', order_id: id, total_cents: order.totalCents });
    return order;
  }

  async setStatus(id: string, input: StatusInput): Promise<Order> {
    const status = input.status as OrderStatus;
    if (!PROGRESS.includes(status)) throw new BadRequestException(`status is one of ${PROGRESS.join(', ')}`);
    const order = await this.one(id);
    if (order.status === 'refunded') return order; // given back while it was on its way
    const change = { status, carrier: input.carrier ?? order.carrier, tracking: input.tracking ?? order.tracking };
    await query('UPDATE order', () => this.orders.update({ id }, change));
    this.logger.log({ message: `order ${status}`, order_id: id, carrier: change.carrier });
    return { ...order, ...change };
  }

  // ── The steps of a checkout ─────────────────────────────────────────

  private price(items: { sku: string; qty: number }[], promo: string | undefined, tier: string) {
    return step('price the order', { feature: 'checkout.pricing' }, async (span) => {
      const quotes = await Promise.all(items.map((item) => this.shop.quote(item.sku)));
      const lines: OrderLine[] = quotes.map((quote, i) => ({
        sku: quote.sku,
        title: quote.title,
        priceCents: quote.priceCents,
        qty: items[i].qty,
      }));
      const subtotal = lines.reduce((sum, line) => sum + line.priceCents * line.qty, 0);
      try {
        const discount = discountOf(promo, subtotal, tier);
        span?.setAttribute('order.subtotal_cents', subtotal);
        span?.setAttribute('order.discount_cents', discount?.cents ?? 0);
        return { lines, discount, totalCents: subtotal - (discount?.cents ?? 0) };
      } catch (err) {
        if (err instanceof PromoRefused) this.logger.warn({ message: 'promo code refused', reason: err.reason });
        throw err;
      }
    });
  }

  /** Every line at once. When one is sold out, the others go back. */
  private reserve(items: { sku: string; qty: number }[]): Promise<Reservation[]> {
    return step('reserve the stock', { feature: 'checkout.stock' }, async () => {
      const asked = await Promise.allSettled(items.map((item) => this.shop.reserve(item.sku, item.qty)));
      const held = asked.flatMap((one) => (one.status === 'fulfilled' ? [one.value] : []));
      const refused = asked.find((one) => one.status === 'rejected');
      if (refused) {
        await this.release(held);
        throw refused.reason;
      }
      return held;
    });
  }

  private async release(reservations: Reservation[]): Promise<void> {
    await Promise.all(reservations.map((reservation) => this.shop.release(reservation.id)));
  }

  /**
   * Puts the order on the queue for the fulfilment worker, with this trace's
   * traceparent on the message: the worker's spans, seconds later and in
   * Python, join the checkout's trace.
   */
  private announce(order: Order): Promise<void> {
    const attributes = { 'messaging.system': 'valkey', 'messaging.destination.name': QUEUE, 'messaging.operation.type': 'send' };
    return step(`send ${QUEUE}`, { kind: PRODUCER, attributes }, async (span) => {
      const trace = currentTrace();
      const message = JSON.stringify({
        order_id: order.id,
        skus: order.lines.map((line) => line.sku),
        books: order.qty,
        tier: order.tier,
        paid_at: order.createdAt,
      });
      const traceparent = trace && span ? `00-${trace.traceId}-${span.spanId}-01` : '';
      try {
        await this.cache.run('XADD', (client) =>
          client.xadd(QUEUE, 'MAXLEN', '~', QUEUE_KEEPS, '*', 'message', message, 'traceparent', traceparent),
        );
      } catch (err) {
        // The order is paid: losing the message must not fail it.
        this.logger.error({ message: 'order not sent to fulfilment', order_id: order.id, reason: String(err) });
      }
    });
  }
}
