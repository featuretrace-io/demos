import { Body, Controller, Get, Post } from '@nestjs/common';
import { Feature } from '@featuretrace.io/sdk';
import { CheckoutInput, OrdersService } from './orders.service';

@Controller('orders')
export class OrdersController {
  constructor(private readonly orders: OrdersService) {}

  @Get()
  @Feature('list-orders')
  list() {
    return this.orders.list();
  }

  @Post()
  @Feature('checkout')
  checkout(@Body() body: CheckoutInput) {
    return this.orders.checkout(body);
  }
}
