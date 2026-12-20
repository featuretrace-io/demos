import { createCounter, createHistogram } from '@featuretrace/sdk';
import { BadRequestException, Injectable, Logger } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { Repository } from 'typeorm';
import { CatalogClient } from './catalog.client';
import { InventoryClient } from './inventory.client';
import { Order } from './order.entity';
import { PaymentsClient } from './payments.client';

export interface CheckoutInput {
  email?: string;
  sku?: string;
  qty?: number;
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

// Counted for every order, whatever the agent keeps of its traces. Labels are
// short lists of values: a sku or an order id would make a series of each.
const ordersPlaced = createCounter('orders.placed', { unit: '{order}', description: 'Orders paid and stored.' });
const revenue = createCounter('orders.revenue', { unit: 'USD', description: 'What paid orders add up to.' });
const orderValue = createHistogram('orders.value', {
  unit: 'USD',
  description: 'What one order is worth.',
  buckets: [10, 15, 20, 30, 45, 60, 90, 150],
});
const checkoutFailures = createCounter('checkout.failures', {
  unit: '{checkout}',
  description: 'Checkouts that ended without an order, by the step that stopped them.',
});

type Step = 'price' | 'stock' | 'payment' | 'order';

async function counted<T>(step: Step, work: Promise<T>): Promise<T> {
  try {
    return await work;
  } catch (err) {
    checkoutFailures.add(1, { step });
    throw err;
  }
}

@Injectable()
export class OrdersService {
  private readonly logger = new Logger(OrdersService.name);

  constructor(
    @InjectRepository(Order) private readonly orders: Repository<Order>,
    private readonly catalog: CatalogClient,
    private readonly inventory: InventoryClient,
    private readonly payments: PaymentsClient,
  ) {}

  list(): Promise<Order[]> {
    return this.orders.find({ order: { createdAt: 'DESC' }, take: 20 });
  }

  async checkout(input: CheckoutInput): Promise<Order> {
    const email = input.email?.trim().toLowerCase() ?? '';
    const sku = input.sku?.trim() ?? '';
    const qty = input.qty ?? 1;
    if (!EMAIL.test(email) || !sku || !Number.isInteger(qty) || qty < 1 || qty > 5) {
      this.logger.warn({ message: 'invalid checkout', email, sku, qty });
      throw new BadRequestException('email, sku, and a quantity from 1 to 5 are required');
    }

    this.logger.log({ message: 'checkout started', email, sku, qty });
    const book = await counted('price', this.catalog.quote(sku));
    const totalCents = book.priceCents * qty;

    const reservation = await counted('stock', this.inventory.reserve(sku, qty));
    try {
      const charge = await counted('payment', this.payments.charge(totalCents, reservation.id));
      const order = await counted(
        'order',
        this.orders.save(this.orders.create({ email, sku, title: book.title, qty, totalCents, status: 'paid' })),
      );
      ordersPlaced.add(1);
      revenue.add(totalCents / 100);
      orderValue.record(totalCents / 100);
      this.logger.log({
        message: 'order paid',
        order_id: order.id,
        charge_id: charge.id,
        total_cents: totalCents,
        sku,
      });
      return order;
    } catch (err) {
      await this.inventory.release(reservation.id);
      throw err;
    }
  }
}
