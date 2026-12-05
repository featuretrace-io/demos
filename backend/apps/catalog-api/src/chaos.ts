import { BadRequestException, Body, Controller, Get, Injectable, Post } from '@nestjs/common';

export type CatalogChaos = 'off' | 'slow';

const MODES = new Set<CatalogChaos>(['off', 'slow']);

/** Process-wide fault the demo flips so every search slows down at once. */
@Injectable()
export class ChaosState {
  mode: CatalogChaos = 'off';

  set(mode: string): CatalogChaos {
    if (!MODES.has(mode as CatalogChaos)) {
      throw new BadRequestException('mode must be off or slow');
    }
    this.mode = mode as CatalogChaos;
    return this.mode;
  }
}

@Controller('chaos')
export class ChaosController {
  constructor(private readonly chaos: ChaosState) {}

  @Get()
  current() {
    return { mode: this.chaos.mode };
  }

  @Post()
  update(@Body() body: { mode?: string }) {
    return { mode: this.chaos.set(body.mode ?? '') };
  }
}
