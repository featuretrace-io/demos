import { UnprocessableEntityException } from '@nestjs/common';

export interface Discount {
  promo: string;
  cents: number;
}

const PROMOS: Record<string, { percent: number; goldOnly?: boolean; ended?: string }> = {
  WELCOME10: { percent: 10 },
  GOLD20: { percent: 20, goldOnly: true },
  SUMMER25: { percent: 25, ended: '2026-09-21' },
};

export class PromoRefused extends UnprocessableEntityException {
  constructor(
    readonly reason: 'unknown' | 'ended' | 'gold_only',
    message: string,
  ) {
    super(message);
  }
}

/** What a promo code takes off, or PromoRefused with why not. */
export function discountOf(code: string | undefined, subtotalCents: number, tier: string): Discount | undefined {
  const promo = code?.trim().toUpperCase();
  if (!promo) return undefined;
  const terms = PROMOS[promo];
  if (!terms) throw new PromoRefused('unknown', `no promo code ${promo}`);
  if (terms.ended) throw new PromoRefused('ended', `${promo} ended on ${terms.ended}`);
  if (terms.goldOnly && tier !== 'gold') throw new PromoRefused('gold_only', `${promo} is for gold readers`);
  return { promo, cents: Math.round((subtotalCents * terms.percent) / 100) };
}
