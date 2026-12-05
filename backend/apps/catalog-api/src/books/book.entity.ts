import { Column, Entity, PrimaryGeneratedColumn } from 'typeorm';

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

  @Column({ name: 'price_cents', type: 'int' })
  priceCents: number;
}
