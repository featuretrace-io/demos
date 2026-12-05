import { Module } from '@nestjs/common';
import { TypeOrmModule } from '@nestjs/typeorm';
import { HealthController } from '@featuretrace.io/sdk';
import { Book } from './books/book.entity';
import { BooksController } from './books/books.controller';
import { BooksService } from './books/books.service';
import { ChaosController, ChaosState } from './chaos';

@Module({
  imports: [
    TypeOrmModule.forRoot({
      type: 'postgres',
      url: process.env.DATABASE_URL ?? 'postgres://demo:demo@localhost:5432/catalog',
      autoLoadEntities: true,
      synchronize: true, // demo only: creates the schema on startup
    }),
    TypeOrmModule.forFeature([Book]),
  ],
  controllers: [HealthController, BooksController, ChaosController],
  providers: [BooksService, ChaosState],
})
export class AppModule {}
