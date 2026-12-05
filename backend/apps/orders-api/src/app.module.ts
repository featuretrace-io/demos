import { Module } from '@nestjs/common';
import { TypeOrmModule } from '@nestjs/typeorm';
import { HealthController } from '@featuretrace.io/sdk';
import { CatalogClient } from './orders/catalog.client';
import { InventoryClient } from './orders/inventory.client';
import { Order } from './orders/order.entity';
import { OrdersController } from './orders/orders.controller';
import { OrdersService } from './orders/orders.service';
import { PaymentsClient } from './orders/payments.client';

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
  controllers: [HealthController, OrdersController],
  providers: [OrdersService, CatalogClient, InventoryClient, PaymentsClient],
})
export class AppModule {}
