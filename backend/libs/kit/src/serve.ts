import { JsonLogger, flushMetrics, flushSpans, instrument } from '@featuretrace/sdk';
import { NestFactory } from '@nestjs/core';

/**
 * Starts a service, and stops it without losing its last words: the SDK sends
 * spans twice a second, so on a deploy the final half second is still here
 * when the process is told to go.
 */
export async function serve(name: string, module: new () => unknown): Promise<void> {
  const app = await NestFactory.create(module, { logger: new JsonLogger(name) });
  instrument(app);
  process.once('SIGTERM', async () => {
    await app.close(); // after the requests in hand
    await Promise.all([flushSpans(), flushMetrics()]);
    process.exit(0);
  });
  await app.listen(process.env.PORT ?? 3000);
}
