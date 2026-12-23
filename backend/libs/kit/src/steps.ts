import { Span, SpanKind, TraceContext, currentTrace, newSpanId, runWithTrace } from '@featuretrace/sdk';

interface StepOptions {
  /**
   * The part of the feature this step is: checkout.payment inside checkout.
   * The step's span, its logs and the calls it makes carry that name; the
   * request around it keeps its own.
   */
  feature?: string;
  kind?: SpanKind;
  attributes?: Record<string, unknown>;
}

/** OpenTelemetry's span kind for putting a message on a queue. */
export const PRODUCER = 4 as SpanKind;

/**
 * Runs one part of a request as a span of its own, so the waterfall shows
 * where the time went. Outside a request it only runs the work.
 */
export async function step<T>(name: string, options: StepOptions, work: (span?: Span) => Promise<T>): Promise<T> {
  const trace = currentTrace();
  if (!trace) return work();
  const spanId = newSpanId();
  const inside: TraceContext = { ...trace, spanId, parentSpanId: trace.spanId, feature: options.feature ?? trace.feature };
  const span = new Span(trace.traceId, spanId, trace.spanId, name, options.kind ?? SpanKind.Internal, inside);
  for (const [key, value] of Object.entries(options.attributes ?? {})) span.setAttribute(key, value);
  try {
    return await runWithTrace(inside, () => work(span));
  } catch (err) {
    span.setError(err instanceof Error ? err.message : String(err));
    throw err;
  } finally {
    span.end();
  }
}

/** One query to PostgreSQL as a client span: `query('SELECT books', () => repository.find())`. */
export function query<T>(summary: string, work: () => Promise<T>): Promise<T> {
  const [operation] = summary.split(' ');
  return step(
    summary,
    {
      kind: SpanKind.Client,
      attributes: { 'db.system.name': 'postgresql', 'db.operation.name': operation, 'db.query.summary': summary },
    },
    work,
  );
}

export const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));
