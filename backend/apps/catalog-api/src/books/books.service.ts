import { createCounter } from '@featuretrace/sdk';
import { Injectable, Logger, NotFoundException, OnModuleInit } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { Cache, Faults, call, query, sleep } from '@shop/kit';
import { Repository } from 'typeorm';
import { Rating, ReviewsService } from '../reviews/reviews.service';
import { Book } from './book.entity';
import { CATALOG, FIRST_REVIEWS } from './catalog';

const SLOW_MS = 1200;
const LIST_KEY = 'catalog:list';
const LIST_FOR_S = 20;
const BOOK_FOR_S = 60;
/** The page does not wait longer for suggestions: it shows others. */
const SUGGESTIONS_MS = 600;

const searches = createCounter('catalog.searches', {
  unit: '{search}',
  description: 'Searches of the catalog, by result: found something, or empty.',
});
const lookups = createCounter('catalog.cache.lookups', {
  unit: '{lookup}',
  description: 'Reads of the catalog cache, by result: hit or miss.',
});
const suggested = createCounter('catalog.suggestions', {
  unit: '{page}',
  description: 'Book pages, by where their suggestions came from: recommendations-api, or the same shelf when it failed or was late.',
});

type Listed = Pick<Book, 'sku' | 'title' | 'author' | 'genre' | 'year' | 'blurb' | 'limited' | 'priceCents'> & { rating: Rating };

@Injectable()
export class BooksService implements OnModuleInit {
  private readonly logger = new Logger(BooksService.name);
  private readonly recommendations = process.env.RECOMMENDATIONS_API_URL ?? 'http://localhost:3006';
  private readonly inventory = process.env.INVENTORY_API_URL ?? 'http://localhost:3002';

  constructor(
    @InjectRepository(Book) private readonly books: Repository<Book>,
    private readonly reviews: ReviewsService,
    private readonly cache: Cache,
    private readonly faults: Faults,
  ) {}

  async onModuleInit() {
    await this.books.upsert(
      CATALOG.map((book) => ({ limited: false, ...book })),
      ['sku'],
    );
    await this.reviews.seed(
      CATALOG.flatMap((book, i) =>
        [0, 1, 2].map((n) => ({ sku: book.sku, ...FIRST_REVIEWS[(i * 5 + n * 2) % FIRST_REVIEWS.length] })),
      ),
    );
    this.logger.log({ message: 'catalog ready', books: CATALOG.length });
  }

  async list(): Promise<Listed[]> {
    const cached = await this.cached<Listed[]>(LIST_KEY);
    if (cached) return cached;
    const books = await this.rated(await query('SELECT books', () => this.books.find({ order: { title: 'ASC' } })));
    await this.cache.set(LIST_KEY, books, LIST_FOR_S);
    return books;
  }

  async search(text: string): Promise<Listed[]> {
    const q = text.trim();
    if (this.faults.strikes() === 'slow') {
      // A line at the start of the wait gives the trace a start time, so the
      // latency rule sees the full delay and not only the finishing log.
      this.logger.warn({ message: 'search index is rebuilding', delay_ms: SLOW_MS, query: q });
      await sleep(SLOW_MS);
    }
    const found = await this.rated(
      await query('SELECT books by text', () =>
        this.books
          .createQueryBuilder('book')
          .where('book.title ILIKE :q OR book.author ILIKE :q OR book.genre ILIKE :q', { q: `%${q}%` })
          .orderBy('book.title', 'ASC')
          .getMany(),
      ),
    );
    this.logger.log({ message: 'catalog searched', query: q, found: found.length });
    searches.add(1, { result: found.length > 0 ? 'found' : 'empty' });
    return found;
  }

  async one(sku: string): Promise<Book> {
    const cached = await this.cached<Book>(`catalog:book:${sku}`);
    if (cached) return cached;
    const book = await query('SELECT book', () => this.books.findOneBy({ sku }));
    if (!book) {
      this.logger.warn({ message: 'unknown sku', sku });
      throw new NotFoundException(`unknown book ${sku}`);
    }
    await this.cache.set(`catalog:book:${sku}`, book, BOOK_FOR_S);
    return book;
  }

  /** One page, four answers at once: the waterfall shows which one it waited for. */
  async details(sku: string) {
    const book = await this.one(sku);
    const [ratings, reviews, left, suggestions] = await Promise.all([
      this.reviews.ratings([sku]),
      this.reviews.latest(sku),
      this.left(sku),
      this.suggestions(book),
    ]);
    return { ...book, rating: this.reviews.rating(ratings, sku), reviews, left, suggestions };
  }

  /** What is on the shelf, or null when inventory cannot say. */
  private async left(sku: string): Promise<number | null> {
    try {
      const url = `${this.inventory}/stock/${encodeURIComponent(sku)}`;
      return (await call<{ left: number }>(this.logger, 'inventory-api', url, { timeoutMs: 800, optional: true })).left;
    } catch {
      return null;
    }
  }

  /**
   * What else to read. recommendations-api is a Python service with plain
   * OpenTelemetry. When it fails or is late, the page shows the same shelf
   * instead: the reader sees nothing, the trace keeps the failure.
   */
  private async suggestions(book: Book): Promise<Listed[]> {
    const others = (await this.list()).filter((other) => other.sku !== book.sku);
    try {
      const url = `${this.recommendations}/recommendations/${encodeURIComponent(book.sku)}`;
      const { skus } = await call<{ skus: string[] }>(this.logger, 'recommendations-api', url, {
        timeoutMs: SUGGESTIONS_MS,
        optional: true,
      });
      suggested.add(1, { source: 'recommendations' });
      return others.filter((other) => skus.includes(other.sku));
    } catch (err) {
      this.logger.warn({ message: 'suggesting the same shelf instead', sku: book.sku, reason: String(err) });
      suggested.add(1, { source: 'same-shelf' });
      return others.filter((other) => other.genre === book.genre).slice(0, 3);
    }
  }

  private async rated(books: Book[]): Promise<Listed[]> {
    const ratings = await this.reviews.ratings(books.map((book) => book.sku));
    return books.map((book) => ({ ...book, rating: this.reviews.rating(ratings, book.sku) }));
  }

  private async cached<T>(key: string): Promise<T | undefined> {
    const value = await this.cache.get<T>(key);
    lookups.add(1, { result: value === undefined ? 'miss' : 'hit' });
    return value;
  }
}
