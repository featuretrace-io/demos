import { createCounter } from '@featuretrace/sdk';
import { Injectable, Logger, NotFoundException, OnModuleInit } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { Repository } from 'typeorm';
import { ChaosState } from '../chaos';
import { Book } from './book.entity';
import { CATALOG } from './catalog';

const SLOW_MS = 1200;

const searches = createCounter('catalog.searches', {
  unit: '{search}',
  description: 'Searches of the catalog, by result: found something, or empty.',
});

@Injectable()
export class BooksService implements OnModuleInit {
  private readonly logger = new Logger(BooksService.name);

  constructor(
    @InjectRepository(Book) private readonly books: Repository<Book>,
    private readonly chaos: ChaosState,
  ) {}

  async onModuleInit() {
    if ((await this.books.count()) > 0) return;
    await this.books.save(CATALOG.map((book) => this.books.create(book)));
    this.logger.log({ message: 'catalog seeded', books: CATALOG.length });
  }

  list(): Promise<Book[]> {
    return this.books.find({ order: { title: 'ASC' } });
  }

  async search(query: string): Promise<Book[]> {
    const q = query.trim();
    if (this.chaos.mode === 'slow') {
      // A line at the start of the wait gives the trace a start time, so the
      // latency rule sees the full delay and not only the finishing log.
      this.logger.warn({ message: 'search delayed by chaos mode', delay_ms: SLOW_MS, query: q });
      await new Promise((resolve) => setTimeout(resolve, SLOW_MS));
    }
    this.logger.log({ message: 'searching catalog', query: q });
    if (!q) return this.list();
    const found = await this.books
      .createQueryBuilder('book')
      .where('book.title ILIKE :q OR book.author ILIKE :q', { q: `%${q}%` })
      .orderBy('book.title', 'ASC')
      .getMany();
    searches.add(1, { result: found.length > 0 ? 'found' : 'empty' });
    return found;
  }

  async one(sku: string): Promise<Book> {
    const book = await this.books.findOneBy({ sku });
    if (!book) {
      this.logger.warn({ message: 'unknown sku', sku });
      throw new NotFoundException(`unknown book ${sku}`);
    }
    this.logger.log({ message: 'book looked up', sku, price_cents: book.priceCents });
    return book;
  }
}
