import { Body, Controller, Get, Headers, Param, ParseUUIDPipe, Post } from '@nestjs/common';
import { Feature } from '@featuretrace/sdk';
import { CheckoutInput, OrdersService, StatusInput } from './orders.service';

@Controller('orders')
export class OrdersController {
  constructor(private readonly orders: OrdersService) {}

  /** The latest orders: a reader's, else everyone's. The email comes in a header, because the address of a request is logged. */
  @Get()
  @Feature('orders')
  list(@Headers('x-reader-email') email?: string) {
    return this.orders.list(email);
  }

  @Get(':id')
  @Feature('orders.track')
  one(@Param('id', ParseUUIDPipe) id: string) {
    return this.orders.one(id);
  }

  @Post()
  @Feature('checkout')
  checkout(@Body() body: CheckoutInput, @Headers('x-session-token') session?: string, @Headers('x-cart-id') cart?: string) {
    return this.orders.checkout(body, { session, cart });
  }

  @Post(':id/refund')
  @Feature('orders.refund')
  refund(@Param('id', ParseUUIDPipe) id: string) {
    return this.orders.refund(id);
  }

  /** The fulfilment worker says how far an order is. */
  @Post(':id/status')
  @Feature('fulfilment')
  status(@Param('id', ParseUUIDPipe) id: string, @Body() body: StatusInput) {
    return this.orders.setStatus(id, body);
  }
}
