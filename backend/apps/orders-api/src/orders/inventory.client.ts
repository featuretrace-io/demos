import { Injectable, Logger } from '@nestjs/common';
import { propagationHeaders } from '@featuretrace.io/sdk';
import { downstream, readBody } from './catalog.client';

export interface Reservation {
  id: string;
  sku: string;
  qty: number;
}

/** Reserves and releases stock on inventory-api, on the caller's trace. */
@Injectable()
export class InventoryClient {
  private readonly logger = new Logger(InventoryClient.name);
  private readonly baseUrl = process.env.INVENTORY_API_URL ?? 'http://localhost:3002';

  async reserve(sku: string, qty: number): Promise<Reservation> {
    this.logger.log({ message: 'reserving stock', sku, qty });
    const body = (await this.post('/reservations', { sku, qty })) as Partial<Reservation>;
    if (!body.id) throw downstream(502, 'inventory service returned no reservation');
    return { id: body.id, sku: body.sku ?? sku, qty: body.qty ?? qty };
  }

  /** Best-effort. A failed release is logged and does not hide the original error. */
  async release(id: string): Promise<void> {
    this.logger.log({ message: 'releasing stock', reservation_id: id });
    try {
      await this.post(`/reservations/${encodeURIComponent(id)}/release`, {});
    } catch (err) {
      this.logger.warn({ message: 'could not release stock', reservation_id: id, error: String(err) });
    }
  }

  private async post(path: string, payload: unknown): Promise<unknown> {
    const headers = propagationHeaders();
    headers['content-type'] = 'application/json';
    let res: Response;
    try {
      res = await fetch(`${this.baseUrl}${path}`, { method: 'POST', headers, body: JSON.stringify(payload) });
    } catch (err) {
      this.logger.error({ message: 'inventory-api unreachable', error: String(err) });
      throw downstream(502, 'inventory service unavailable');
    }
    return readBody(this.logger, 'inventory-api', res);
  }
}
