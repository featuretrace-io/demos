import { Column, Entity, PrimaryGeneratedColumn } from 'typeorm';

// Columns with a default can be added to a database an older version of the
// demo made.
@Entity('books')
export class Book {
  @PrimaryGeneratedColumn('uuid')
  id: string;

  @Column({ unique: true })
  sku: string;

  @Column()
  title: string;

  @Column()
  author: string;

  @Column({ default: 'classics' })
  genre: string;

  @Column({ type: 'int', default: 0 })
  year: number;

  @Column({ default: '' })
  blurb: string;

  @Column({ default: false })
  limited: boolean;

  @Column({ name: 'price_cents', type: 'int' })
  priceCents: number;
}
