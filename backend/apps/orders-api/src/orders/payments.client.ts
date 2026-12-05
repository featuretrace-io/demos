import { Injectable, Logger } from '@nestjs/common';
import { propagationHeaders } from '@featuretrace.io/sdk';
import { downstream, readBody } from './catalog.client';

export interface Charge {
  id: string;
  amountCents: number;
  status: string;
}

/** Charges a card on payments-api, on the caller's trace. */
@Injectable()
export class PaymentsClient {
  private readonly logger = new Logger(PaymentsClient.name);
  private readonly baseUrl = process.env.PAYMENTS_API_URL ?? 'http://localhost:3003';

  async charge(amountCents: number, orderRef: string): Promise<Charge> {
    this.logger.log({ message: 'charging card', amount_cents: amountCents, order_ref: orderRef });
    const headers = propagationHeaders();
    headers['content-type'] = 'application/json';
    let res: Response;
    try {
      res = await fetch(`${this.baseUrl}/charges`, {
        method: 'POST',
        headers,
        body: JSON.stringify({ amount_cents: amountCents, order_ref: orderRef }),
      });
    } catch (err) {
      this.logger.error({ message: 'payments-api unreachable', error: String(err) });
      throw downstream(502, 'payment service unavailable');
    }
    const body = (await readBody(this.logger, 'payments-api', res)) as { id?: string; status?: string };
    if (!body.id) throw downstream(502, 'payment service returned no charge');
    return { id: body.id, amountCents, status: body.status ?? 'authorized' };
  }
}
