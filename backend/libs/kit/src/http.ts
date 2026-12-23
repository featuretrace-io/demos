import { HttpException, Logger } from '@nestjs/common';
import { tracedFetch } from '@featuretrace/sdk';

interface CallOptions {
  method?: string;
  body?: unknown;
  headers?: Record<string, string>;
  timeoutMs?: number;
  /** The caller can do without the answer: no answer is a warning, not an error. */
  optional?: boolean;
}

/**
 * Calls another service of the shop on the request's trace. Its refusal is
 * passed on with its status and message. The service that failed has logged
 * the error; its callers log a warning, so one outage is not an error in
 * every service it passes through.
 */
export async function call<T>(logger: Logger, service: string, url: string, options: CallOptions = {}): Promise<T> {
  const { method = 'GET', body, headers = {}, timeoutMs = 5000, optional = false } = options;
  let res: Response;
  try {
    res = await tracedFetch(url, {
      method,
      headers: body === undefined ? headers : { 'content-type': 'application/json', ...headers },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch (err) {
    const late = err instanceof Error && err.name === 'TimeoutError';
    const message = late ? `${service} did not answer in time` : `${service} is unreachable`;
    const entry = { message, reason: String(err), timeout_ms: timeoutMs };
    if (optional) logger.warn(entry);
    else logger.error(entry);
    throw new HttpException(message, late ? 504 : 502);
  }
  const answer = (await res.json().catch(() => ({}))) as { message?: unknown };
  if (res.ok) return answer as T;
  const reason = typeof answer.message === 'string' ? answer.message : `${service} returned ${res.status}`;
  logger.warn({ message: `${service} refused`, status: res.status, reason });
  throw new HttpException(reason, res.status);
}
