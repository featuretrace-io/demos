import { Module } from '@nestjs/common';
import { TypeOrmModule } from '@nestjs/typeorm';
import { HealthController } from '@featuretrace/sdk';
import { Cache } from '@shop/kit';
import { Order } from './orders/order.entity';
import { OrdersController } from './orders/orders.controller';
import { OrdersService } from './orders/orders.service';
import { ShopClient } from './orders/shop.client';
import { ReportsController } from './reports/reports.controller';

@Module({
  imports: [
    TypeOrmModule.forRoot({
      type: 'postgres',
      url: process.env.DATABASE_URL ?? 'postgres://demo:demo@localhost:5432/orders',
      autoLoadEntities: true,
      synchronize: true, // demo only: creates the schema on startup
    }),
    TypeOrmModule.forFeature([Order]),
  ],
  controllers: [HealthController, OrdersController, ReportsController],
  providers: [OrdersService, ShopClient, Cache],
})
export class AppModule {}
