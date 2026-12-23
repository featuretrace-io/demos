import { serve } from '@shop/kit';
import { AppModule } from './app.module';

void serve('catalog-api', AppModule);
