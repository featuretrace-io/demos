export interface Book {
  sku: string;
  title: string;
  author: string;
  priceCents: number;
}

export interface Order {
  id: string;
  email: string;
  sku: string;
  title: string;
  qty: number;
  totalCents: number;
  status: string;
  createdAt: string;
}

/** Outcome of an API call, with the trace id it was sent under. */
export interface Traced<T> {
  traceId: string;
  status: number;
  ok: boolean;
  data?: T;
  error?: string;
}

export type Incident =
  | 'off'
  | 'payment-outage'
  | 'slow-acquirer'
  | 'card-declines'
  | 'stock-contention'
  | 'warehouse-down'
  | 'slow-search';

export function listBooks(): Promise<Traced<Book[]>> {
  return call('browse-catalog', '/books');
}

export function searchBooks(query: string): Promise<Traced<Book[]>> {
  return call('search-books', `/books/search?q=${encodeURIComponent(query)}`);
}

export function listOrders(): Promise<Traced<Order[]>> {
  return call('list-orders', '/orders');
}

export function checkout(email: string, sku: string, qty: number): Promise<Traced<Order>> {
  return call('checkout', '/orders', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ email, sku, qty }),
  });
}

/** Flips the shop-wide fault. One incident at a time; the others are cleared. */
export async function setIncident(incident: Incident): Promise<void> {
  const payments =
    incident === 'payment-outage' ? 'outage' : incident === 'slow-acquirer' ? 'slow' : incident === 'card-declines' ? 'decline' : 'off';
  const inventory = incident === 'stock-contention' ? 'contention' : incident === 'warehouse-down' ? 'outage' : 'off';
  const catalog = incident === 'slow-search' ? 'slow' : 'off';
  const results = await Promise.all([
    postChaos('/chaos/payments', payments),
    postChaos('/chaos/inventory', inventory),
    postChaos('/chaos/catalog', catalog),
  ]);
  const failed = results.find((res) => !res.ok);
  if (failed) throw new Error(failed.error ?? 'Could not set the incident');
}

export function money(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

async function postChaos(path: string, mode: string): Promise<Traced<unknown>> {
  return call('ops', path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ mode }),
  });
}

// Every call starts a trace. nginx and each service log this id and feature,
// so FeatureTrace can line their logs up.
async function call<T>(feature: string, path: string, init: RequestInit = {}): Promise<Traced<T>> {
  const traceId = randomHex(16);
  const headers = new Headers(init.headers);
  headers.set('x-trace-id', traceId);
  headers.set('x-feature', feature);

  try {
    const res = await fetch(`/api${path}`, { ...init, headers });
    const body = await res.json().catch(() => undefined);
    if (res.ok) return { traceId, status: res.status, ok: true, data: body as T };
    return { traceId, status: res.status, ok: false, error: errorMessage(body) ?? res.statusText };
  } catch {
    return { traceId, status: 0, ok: false, error: 'Network error: is the shop running?' };
  }
}

function errorMessage(body: unknown): string | undefined {
  const message = (body as { message?: unknown } | undefined)?.message;
  if (Array.isArray(message)) return message.join(', ');
  return typeof message === 'string' ? message : undefined;
}

// crypto.randomUUID only exists on https/localhost; colleagues may open the
// demo over a LAN IP.
function randomHex(bytes: number): string {
  const buf = crypto.getRandomValues(new Uint8Array(bytes));
  return Array.from(buf, (b) => b.toString(16).padStart(2, '0')).join('');
}
