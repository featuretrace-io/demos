import { Column, CreateDateColumn, Entity, PrimaryGeneratedColumn } from 'typeorm';

@Entity('orders')
export class Order {
  @PrimaryGeneratedColumn('uuid')
  id: string;

  @Column()
  email: string;

  @Column()
  sku: string;

  @Column()
  title: string;

  @Column({ type: 'int' })
  qty: number;

  @Column({ name: 'total_cents', type: 'int' })
  totalCents: number;

  @Column({ default: 'paid' })
  status: string;

  @CreateDateColumn({ name: 'created_at', type: 'timestamptz' })
  createdAt: Date;
}
