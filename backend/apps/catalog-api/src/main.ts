import { NestFactory } from '@nestjs/core';
import { JsonLogger, instrument } from '@featuretrace.io/sdk';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule, { logger: new JsonLogger('catalog-api') });
  instrument(app);
  app.enableShutdownHooks();
  await app.listen(process.env.PORT ?? 3000);
}

bootstrap();
