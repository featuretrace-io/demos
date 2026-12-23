import { Injectable, Logger } from '@nestjs/common';
import { call } from '@shop/kit';

export interface Quote {
  sku: string;
  title: string;
  priceCents: number;
}

export interface Reservation {
  id: string;
  sku: string;
  qty: number;
}

export interface Shopper {
  email: string;
  name: string;
  tier: string;
}

export interface Card {
  brand?: string;
  last4?: string;
}

export interface ChargeRequest {
  amountCents: number;
  discountCents: number;
  lines: number;
  orderRef: string;
  tier: string;
  card: Card;
}

const url = (name: string, fallback: string) => process.env[name] ?? fallback;

/** The other services, called on the request's trace: a client span each. */
@Injectable()
export class ShopClient {
  private readonly logger = new Logger(ShopClient.name);
  private readonly accounts = url('ACCOUNTS_API_URL', 'http://localhost:3004');
  private readonly cart = url('CART_API_URL', 'http://localhost:3005');
  private readonly catalog = url('CATALOG_API_URL', 'http://localhost:3001');
  private readonly inventory = url('INVENTORY_API_URL', 'http://localhost:3002');
  private readonly payments = url('PAYMENTS_API_URL', 'http://localhost:3003');

  /** Whose session it is, or undefined: a checkout does not need one. */
  async shopper(token: string | undefined): Promise<Shopper | undefined> {
    if (!token) return undefined;
    try {
      return await call<Shopper>(this.logger, 'accounts-api', `${this.accounts}/sessions/current`, {
        headers: { 'x-session-token': token },
        timeoutMs: 1000,
        optional: true,
      });
    } catch {
      return undefined;
    }
  }

  quote(sku: string): Promise<Quote> {
    return call<Quote>(this.logger, 'catalog-api', `${this.catalog}/books/${encodeURIComponent(sku)}`);
  }

  reserve(sku: string, qty: number): Promise<Reservation> {
    return call<Reservation>(this.logger, 'inventory-api', `${this.inventory}/reservations`, { method: 'POST', body: { sku, qty } });
  }

  /** Best effort. A failed release is logged and does not hide the first error. */
  async release(id: string): Promise<void> {
    try {
      await call(this.logger, 'inventory-api', `${this.inventory}/reservations/${encodeURIComponent(id)}/release`, { method: 'POST', body: {} });
    } catch (err) {
      this.logger.warn({ message: 'could not release stock', reservation_id: id, reason: String(err) });
    }
  }

  charge(request: ChargeRequest): Promise<{ id: string }> {
    return call(this.logger, 'payments-api', `${this.payments}/charges`, {
      method: 'POST',
      body: {
        amount_cents: request.amountCents,
        discount_cents: request.discountCents,
        lines: request.lines,
        order_ref: request.orderRef,
        customer_tier: request.tier,
        card: request.card,
      },
    });
  }

  refund(chargeId: string, amountCents: number): Promise<{ id: string }> {
    return call(this.logger, 'payments-api', `${this.payments}/refunds`, {
      method: 'POST',
      body: { charge_id: chargeId, amount_cents: amountCents },
    });
  }

  /** Best effort: a full cart after an order is a nuisance, not a failure. */
  async emptyCart(cartId: string | undefined): Promise<void> {
    if (!cartId) return;
    try {
      await call(this.logger, 'cart-api', `${this.cart}/cart`, { method: 'DELETE', headers: { 'x-cart-id': cartId }, timeoutMs: 800, optional: true });
    } catch {
      // The client logged it.
    }
  }
}
