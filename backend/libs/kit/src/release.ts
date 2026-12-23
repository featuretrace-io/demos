import { createHash } from 'node:crypto';

/**
 * Which release of the service this process is. One image holds every release
 * of the demo; the service.version it is started with, which FeatureTrace
 * sees too, chooses (see `./demo deploy`). What follows a dash is not looked
 * at: 1.5.0-2 is 1.5.0, shipped again.
 */
export const RELEASE = /(?:^|,)\s*service\.version=([^,-]*)/.exec(process.env.OTEL_RESOURCE_ATTRIBUTES ?? '')?.[1]?.trim() ?? '';

/** Stands for a person in telemetry: always the same for an email, and not the email. */
export function userId(email: string): string {
  return `u_${createHash('sha256').update(email.trim().toLowerCase()).digest('hex').slice(0, 12)}`;
}
