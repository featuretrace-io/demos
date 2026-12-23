import { serve } from '@shop/kit';
import { AppModule } from './app.module';

void serve('orders-api', AppModule);
