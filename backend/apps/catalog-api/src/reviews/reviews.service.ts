import { createCounter } from '@featuretrace/sdk';
import { BadRequestException, Injectable, Logger } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { RELEASE, query } from '@shop/kit';
import { Repository } from 'typeorm';
import { Review } from './review.entity';

export interface Rating {
  stars: number;
  reviews: number;
}

export interface ReviewInput {
  reader?: string;
  stars?: number;
  text?: string;
}

const NO_RATING: Rating = { stars: 0, reviews: 0 };
const KEEP_PER_BOOK = 50;

const written = createCounter('catalog.reviews', { unit: '{review}', description: 'Reviews written by readers, by stars.' });

@Injectable()
export class ReviewsService {
  private readonly logger = new Logger(ReviewsService.name);

  constructor(@InjectRepository(Review) private readonly reviews: Repository<Review>) {}

  latest(sku: string): Promise<Review[]> {
    return query('SELECT reviews', () => this.reviews.find({ where: { sku }, order: { createdAt: 'DESC' }, take: 4 }));
  }

  /**
   * The rating of each book.
   *
   * Release 1.5.0 asks for one book at a time (the N+1 mistake, see
   * ratingsOneByOne); 1.5.1 is repaired.
   */
  async ratings(skus: string[]): Promise<Map<string, Rating>> {
    if (skus.length === 0) return new Map();
    if (RELEASE === '1.5.0') return this.ratingsOneByOne(skus);
    const rows = await query('SELECT ratings', () =>
      this.reviews
        .createQueryBuilder('review')
        .select('review.sku', 'sku')
        .addSelect('avg(review.stars)', 'stars')
        .addSelect('count(*)', 'reviews')
        .where('review.sku IN (:...skus)', { skus })
        .groupBy('review.sku')
        .getRawMany<{ sku: string; stars: string; reviews: string }>(),
    );
    return new Map(rows.map((row) => [row.sku, { stars: Number(row.stars), reviews: Number(row.reviews) }]));
  }

  rating(ratings: Map<string, Rating>, sku: string): Rating {
    return ratings.get(sku) ?? NO_RATING;
  }

  // The deploy part of the demo ships this: a query per book, where one
  // answers for all. pg_sleep stands for the size of a real reviews table.
  private async ratingsOneByOne(skus: string[]): Promise<Map<string, Rating>> {
    const ratings = new Map<string, Rating>();
    for (const sku of skus) {
      const [row] = await query('SELECT rating of one book', () =>
        this.reviews.query(
          `WITH big_table AS MATERIALIZED (SELECT pg_sleep(0.045))
           SELECT avg(stars) AS stars, count(*) AS reviews FROM reviews, big_table WHERE sku = $1`,
          [sku],
        ) as Promise<{ stars: string | null; reviews: string }[]>,
      );
      ratings.set(sku, { stars: Number(row.stars ?? 0), reviews: Number(row.reviews) });
    }
    return ratings;
  }

  async write(sku: string, input: ReviewInput): Promise<Review> {
    const reader = input.reader?.trim().slice(0, 40) ?? '';
    const text = input.text?.trim().slice(0, 280) ?? '';
    const stars = input.stars ?? 0;
    if (!reader || !text || !Number.isInteger(stars) || stars < 1 || stars > 5) {
      this.logger.warn({ message: 'review refused', sku, stars });
      throw new BadRequestException('reader, text, and 1 to 5 stars are required');
    }
    const review = await query('INSERT review', () => this.reviews.save(this.reviews.create({ sku, reader, stars, text })));
    // A load test writes many: the oldest make room.
    await query('DELETE old reviews', () =>
      this.reviews.query(
        'DELETE FROM reviews WHERE sku = $1 AND id NOT IN (SELECT id FROM reviews WHERE sku = $1 ORDER BY created_at DESC LIMIT $2)',
        [sku, KEEP_PER_BOOK],
      ),
    );
    written.add(1, { stars });
    this.logger.log({ message: 'review written', sku, stars });
    return review;
  }

  async seed(reviews: Pick<Review, 'sku' | 'reader' | 'stars' | 'text'>[]): Promise<void> {
    if ((await this.reviews.count()) > 0) return;
    await this.reviews.save(reviews.map((review) => this.reviews.create(review)));
  }
}
