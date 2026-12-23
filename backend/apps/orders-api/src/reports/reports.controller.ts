import { Feature, markLongProcess } from '@featuretrace/sdk';
import { Controller, Get, Logger } from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { query, sleep, step } from '@shop/kit';
import { Repository } from 'typeorm';
import { Order } from '../orders/order.entity';

const STEP_MS = 3000;

interface Row {
  title: string;
  orders: string;
  cents: string;
}

/**
 * The back office's sales report. It takes nine seconds on purpose.
 *
 * markLongProcess() tells the agent not to wait for the end: it keeps the
 * trace at once and streams the rest, so the report shows up in FeatureTrace
 * while it is still running.
 */
@Controller('reports')
export class ReportsController {
  private readonly logger = new Logger(ReportsController.name);

  constructor(@InjectRepository(Order) private readonly orders: Repository<Order>) {}

  @Get('sales')
  @Feature('reports')
  async sales() {
    markLongProcess('orders-api');
    this.logger.log({ message: 'sales report started' });
    const totals = await this.part('collect the orders', () =>
      query('SELECT order totals', () =>
        this.orders
          .createQueryBuilder('o')
          .select('count(*)', 'orders')
          .addSelect('coalesce(sum(o.total_cents), 0)', 'cents')
          .where("o.status != 'refunded'")
          .getRawOne<{ orders: string; cents: string }>(),
      ),
    );
    const best = await this.part('rank the books', () =>
      query('SELECT best sellers', () =>
        this.orders.query(
          `SELECT line->>'title' AS title, count(*) AS orders, sum((line->>'priceCents')::int * (line->>'qty')::int) AS cents
             FROM orders, jsonb_array_elements(lines) AS line
            WHERE status != 'refunded' GROUP BY 1 ORDER BY 3 DESC LIMIT 5`,
        ) as Promise<Row[]>,
      ),
    );
    const rows = await this.part('render the report', async () =>
      best.map((row) => ({ title: row.title, orders: Number(row.orders), cents: Number(row.cents) })),
    );
    this.logger.log({ message: 'sales report ready', orders: Number(totals?.orders ?? 0) });
    return { orders: Number(totals?.orders ?? 0), cents: Number(totals?.cents ?? 0), best: rows };
  }

  private part<T>(name: string, work: () => Promise<T>): Promise<T> {
    return step(name, {}, async () => {
      this.logger.log({ message: name });
      await sleep(STEP_MS); // a real report reads a year of orders
      return work();
    });
  }
}
