import { BadRequestException, Body, Controller, Get, Injectable, Logger, Post } from '@nestjs/common';
import { Feature } from '@featuretrace/sdk';

export interface Fault {
  mode: string;
  /** Which share of the requests it hits, over 0 and at most 1. */
  share: number;
  /** Only this kind, where a service knows several. */
  only?: string;
}

const HEALTHY: Fault = { mode: 'off', share: 1 };

/**
 * What is wrong with this service right now. The storefront's buttons and
 * the load script set it, so everyone meets the same incident, the way a
 * downstream outage behaves.
 */
@Injectable()
export class Faults {
  current: Fault = HEALTHY;

  constructor(readonly modes: string[]) {}

  /** The mode that hits this request, or off. */
  strikes(): string {
    return this.current.mode !== 'off' && Math.random() < this.current.share ? this.current.mode : 'off';
  }
}

@Controller('chaos')
export class ChaosController {
  private readonly logger = new Logger(ChaosController.name);

  constructor(private readonly faults: Faults) {}

  @Get()
  @Feature('ops')
  read(): Fault {
    return this.faults.current;
  }

  @Post()
  @Feature('ops')
  set(@Body() body: Partial<Fault>): Fault {
    const { mode = '', share = 1, only } = body;
    if (mode !== 'off' && !this.faults.modes.includes(mode)) {
      throw new BadRequestException(`mode is one of off, ${this.faults.modes.join(', ')}`);
    }
    if (!(share > 0 && share <= 1)) throw new BadRequestException('share is over 0 and at most 1');
    this.faults.current = { mode, share, ...(only ? { only } : {}) };
    this.logger.log({ message: 'fault set', mode, share });
    return this.faults.current;
  }
}
