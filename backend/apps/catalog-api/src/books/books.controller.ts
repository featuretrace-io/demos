import { Body, Controller, Get, Param, Post, Query } from '@nestjs/common';
import { Feature } from '@featuretrace/sdk';
import { ReviewInput, ReviewsService } from '../reviews/reviews.service';
import { BooksService } from './books.service';

// catalog and its parts: the dot makes catalog.search a part of catalog, and
// FeatureTrace adds the parts up.
@Controller('books')
export class BooksController {
  constructor(
    private readonly books: BooksService,
    private readonly reviews: ReviewsService,
  ) {}

  @Get()
  @Feature('catalog')
  list() {
    return this.books.list();
  }

  @Get('search')
  @Feature('catalog.search')
  search(@Query('q') q = '') {
    return this.books.search(q);
  }

  /** A price, for the services that sell the book. */
  @Get(':sku')
  @Feature('catalog.book')
  one(@Param('sku') sku: string) {
    return this.books.one(sku);
  }

  /** The book's page: the book, its reviews, what is left, and what else to read. */
  @Get(':sku/details')
  @Feature('catalog.book')
  details(@Param('sku') sku: string) {
    return this.books.details(sku);
  }

  @Post(':sku/reviews')
  @Feature('catalog.review')
  async review(@Param('sku') sku: string, @Body() body: ReviewInput) {
    await this.books.one(sku);
    return this.reviews.write(sku, body);
  }
}
