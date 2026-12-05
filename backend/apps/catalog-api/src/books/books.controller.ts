import { Controller, Get, Param, Query } from '@nestjs/common';
import { Feature } from '@featuretrace.io/sdk';
import { BooksService } from './books.service';

@Controller('books')
export class BooksController {
  constructor(private readonly books: BooksService) {}

  @Get()
  @Feature('browse-catalog')
  list() {
    return this.books.list();
  }

  @Get('search')
  @Feature('search-books')
  search(@Query('q') q = '') {
    return this.books.search(q);
  }

  @Get(':sku')
  @Feature('browse-catalog')
  one(@Param('sku') sku: string) {
    return this.books.one(sku);
  }
}
