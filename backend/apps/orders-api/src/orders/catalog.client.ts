import { HttpException, Injectable, Logger, NotFoundException } from '@nestjs/common';
import { propagationHeaders } from '@featuretrace.io/sdk';

export interface BookQuote {
  sku: string;
  title: string;
  author: string;
  priceCents: number;
}

/** Reads a price from catalog-api on the caller's trace. */
@Injectable()
export class CatalogClient {
  private readonly logger = new Logger(CatalogClient.name);
  private readonly baseUrl = process.env.CATALOG_API_URL ?? 'http://localhost:3001';

  async quote(sku: string): Promise<BookQuote> {
    this.logger.log({ message: 'quoting book', sku });
    const body = await this.get(`/books/${encodeURIComponent(sku)}`);
    const book = body as Partial<BookQuote>;
    if (!book.sku || book.priceCents == null || !book.title) {
      throw new NotFoundException(`unknown book ${sku}`);
    }
    return { sku: book.sku, title: book.title, author: book.author ?? '', priceCents: book.priceCents };
  }

  private async get(path: string): Promise<unknown> {
    let res: Response;
    try {
      res = await fetch(`${this.baseUrl}${path}`, { headers: propagationHeaders() });
    } catch (err) {
      this.logger.error({ message: 'catalog-api unreachable', error: String(err) });
      throw downstream(502, 'catalog service unavailable');
    }
    return readBody(this.logger, 'catalog-api', res);
  }
}

export function downstream(status: number, message: string) {
  return new HttpException(message, status);
}

export async function readBody(logger: Logger, service: string, res: Response): Promise<unknown> {
  const body = (await res.json().catch(() => ({}))) as { message?: unknown };
  if (res.ok) return body;
  const message = typeof body.message === 'string' ? body.message : `${service} returned ${res.status}`;
  if (res.status >= 500) logger.error({ message: `${service} failed`, status: res.status, reason: message });
  else logger.warn({ message: `${service} rejected call`, status: res.status, reason: message });
  throw downstream(res.status, message);
}
