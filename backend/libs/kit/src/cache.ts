import { Injectable, Logger, OnModuleDestroy } from '@nestjs/common';
import { SpanKind } from '@featuretrace/sdk';
import Redis from 'ioredis';
import { step } from './steps';

/** Valkey. Each command inside a request is a client span on its trace. */
@Injectable()
export class Cache implements OnModuleDestroy {
  private readonly logger = new Logger(Cache.name);
  private readonly address = process.env.CACHE_ADDR ?? 'localhost:6379';
  private readonly client: Redis;
  private down = false;

  constructor() {
    const [host, port] = this.address.split(':');
    this.client = new Redis({ host, port: Number(port ?? 6379), commandTimeout: 500, maxRetriesPerRequest: 1, enableOfflineQueue: false });
    // One line when it goes and one when it is back, not one per retry.
    this.client.on('error', (err: Error) => {
      if (!this.down) this.logger.warn({ message: 'cache unreachable', reason: err.message });
      this.down = true;
    });
    this.client.on('ready', () => {
      this.down = false;
    });
  }

  run<T>(operation: string, command: (client: Redis) => Promise<T>, kind: SpanKind = SpanKind.Client): Promise<T> {
    const attributes = { 'db.system.name': 'valkey', 'db.operation.name': operation, 'server.address': this.address };
    return step(`${operation} valkey`, { kind, attributes }, () => command(this.client));
  }

  /** What a key holds, or undefined: also when the cache is down, which must not fail a page. */
  async get<T>(key: string): Promise<T | undefined> {
    try {
      const raw = await this.run('GET', (client) => client.get(key));
      return raw === null ? undefined : (JSON.parse(raw) as T);
    } catch {
      return undefined;
    }
  }

  async set(key: string, value: unknown, seconds: number): Promise<void> {
    try {
      await this.run('SET', (client) => client.set(key, JSON.stringify(value), 'EX', seconds));
    } catch {
      // The next reader asks the database.
    }
  }

  async forget(...keys: string[]): Promise<void> {
    try {
      await this.run('DEL', (client) => client.del(...keys));
    } catch {
      // They expire by themselves.
    }
  }

  onModuleDestroy() {
    this.client.disconnect();
  }
}
