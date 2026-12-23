import { Column, CreateDateColumn, Entity, Index, PrimaryGeneratedColumn } from 'typeorm';

export interface OrderLine {
  sku: string;
  title: string;
  qty: number;
  priceCents: number;
}

export type OrderStatus = 'paid' | 'picked' | 'shipped' | 'delayed' | 'refunded';

// Columns with a default (or null) can be added to a database an older
// version of the demo made.
@Entity('orders')
export class Order {
  @PrimaryGeneratedColumn('uuid')
  id: string;

  @Index()
  @Column()
  email: string;

  /** The first line's sku; lines has them all. */
  @Column()
  sku: string;

  /** What the order is called in a list: "Circe and 2 more". */
  @Column()
  title: string;

  /** Books in the order, over all its lines. */
  @Column({ type: 'int' })
  qty: number;

  @Column({ type: 'jsonb', default: [] })
  lines: OrderLine[];

  @Column({ name: 'total_cents', type: 'int' })
  totalCents: number;

  @Column({ name: 'discount_cents', type: 'int', default: 0 })
  discountCents: number;

  @Column({ type: 'varchar', nullable: true })
  promo: string | null;

  /** gold, standard, or guest: nobody was signed in. */
  @Column({ default: 'guest' })
  tier: string;

  @Column({ name: 'charge_id', type: 'varchar', nullable: true })
  chargeId: string | null;

  @Column({ type: 'varchar', default: 'paid' })
  status: OrderStatus;

  @Column({ type: 'varchar', nullable: true })
  carrier: string | null;

  @Column({ type: 'varchar', nullable: true })
  tracking: string | null;

  @CreateDateColumn({ name: 'created_at', type: 'timestamptz' })
  createdAt: Date;
}
