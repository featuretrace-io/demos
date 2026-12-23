import { Module } from '@nestjs/common';
import { TypeOrmModule } from '@nestjs/typeorm';
import { HealthController } from '@featuretrace/sdk';
import { Cache, ChaosController, Faults } from '@shop/kit';
import { Book } from './books/book.entity';
import { BooksController } from './books/books.controller';
import { BooksService } from './books/books.service';
import { Review } from './reviews/review.entity';
import { ReviewsService } from './reviews/reviews.service';

@Module({
  imports: [
    TypeOrmModule.forRoot({
      type: 'postgres',
      url: process.env.DATABASE_URL ?? 'postgres://demo:demo@localhost:5432/catalog',
      autoLoadEntities: true,
      synchronize: true, // demo only: creates the schema on startup
    }),
    TypeOrmModule.forFeature([Book, Review]),
  ],
  controllers: [HealthController, BooksController, ChaosController],
  providers: [BooksService, ReviewsService, Cache, { provide: Faults, useValue: new Faults(['slow']) }],
})
export class AppModule {}
