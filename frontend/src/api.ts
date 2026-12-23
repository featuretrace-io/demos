// The shop's API, as the browser sees it. Nothing here knows about tracing:
// nginx opens a trace for every call and answers with its id, x-trace-id. All
// the page adds is x-session-id, so that one visit's traces can be found
// together.

export interface Rating {
  stars: number;
  reviews: number;
}

export interface Book {
  sku: string;
  title: string;
  author: string;
  genre: string;
  year: number;
  blurb: string;
  limited: boolean;
  priceCents: number;
  rating?: Rating;
}

export interface Review {
  id: string;
  reader: string;
  stars: number;
  text: string;
}

export interface BookDetails extends Book {
  reviews: Review[];
  /** Copies on the shelf. null: inventory cannot say. */
  left: number | null;
  suggestions: Book[];
}

export interface CartLine {
  sku: string;
  title: string;
  priceCents: number;
  qty: number;
}

export interface CartView {
  items: CartLine[];
  totalCents: number;
}

export interface Reader {
  token: string;
  name: string;
  email: string;
  tier: string;
}

export interface Order {
  id: string;
  title: string;
  qty: number;
  totalCents: number;
  discountCents: number;
  promo: string | null;
  status: 'paid' | 'picked' | 'shipped' | 'delayed' | 'refunded';
  carrier: string | null;
  tracking: string | null;
  createdAt: string;
}

export interface Checkout {
  email?: string;
  items: { sku: string; qty: number }[];
  promo?: string;
  card: { brand: string; last4: string };
}

export interface Fault {
  mode: string;
  share: number;
  only?: string;
}

/** One of /incidents.json, which the load script reads too. */
export interface Incident {
  id: string;
  title: string;
  service: string;
  fault: Fault;
  what: string;
  look: string;
  page: string;
}

/** What came back: the data, or why not. */
export type Answer<T> = { ok: true; data: T } | { ok: false; status: number; error: string };

// ── Every call, for the panel behind the counter ─────────────────────

export interface Call {
  key: number;
  method: string;
  path: string;
  status: number;
  ms: number;
  traceId: string | null;
}

const KEEP = 40;
let calls: Call[] = [];
let made = 0;
const listeners = new Set<() => void>();

export const callLog = {
  read: () => calls,
  subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
};

function remember(call: Omit<Call, 'key'>) {
  calls = [{ ...call, key: ++made }, ...calls].slice(0, KEEP);
  listeners.forEach((listener) => listener());
}

// ── Who is calling ───────────────────────────────────────────────────

const session = kept(sessionStorage, 'northline.session', () => `sess-${randomHex(8)}`);
const cart = kept(localStorage, 'northline.cart', () => `cart-${randomHex(8)}`);
let token = '';

/** The reader signed in, whose token goes with every call. */
export function callAs(reader: Reader | null) {
  token = reader?.token ?? '';
}

async function call<T>(method: string, path: string, body?: unknown, more: Record<string, string> = {}): Promise<Answer<T>> {
  const headers: Record<string, string> = { 'x-session-id': session, 'x-cart-id': cart, ...more };
  if (token) headers['x-session-token'] = token;
  if (body !== undefined) headers['content-type'] = 'application/json';
  const start = performance.now();
  const about = () => ({ method, path, ms: Math.round(performance.now() - start) });
  try {
    const res = await fetch(`/api${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    const answer = await res.json().catch(() => undefined);
    remember({ ...about(), status: res.status, traceId: res.headers.get('x-trace-id') });
    if (res.ok) return { ok: true, data: answer as T };
    return { ok: false, status: res.status, error: reason(answer) ?? `The shop answered ${res.status}.` };
  } catch {
    remember({ ...about(), status: 0, traceId: null });
    return { ok: false, status: 0, error: 'No answer. Is the shop running?' };
  }
}

export const shop = {
  books: () => call<Book[]>('GET', '/books'),
  search: (q: string) => call<Book[]>('GET', `/books/search?q=${encodeURIComponent(q)}`),
  book: (sku: string) => call<BookDetails>('GET', `/books/${encodeURIComponent(sku)}/details`),
  review: (sku: string, review: { reader: string; stars: number; text: string }) =>
    call<Review>('POST', `/books/${encodeURIComponent(sku)}/reviews`, review),
  cart: () => call<CartView>('GET', '/cart'),
  add: (sku: string) => call<CartView>('POST', '/cart/items', { sku, qty: 1 }),
  remove: (sku: string) => call<CartView>('DELETE', `/cart/items/${encodeURIComponent(sku)}`),
  signIn: (email: string, password: string) => call<Reader>('POST', '/sessions', { email, password }),
  signOut: () => call<unknown>('DELETE', '/sessions/current'),
  checkout: (order: Checkout) => call<Order>('POST', '/orders', order),
  // The email is a header: an address ends up in log lines, and who somebody
  // is does not belong there.
  orders: (email: string) => call<Order[]>('GET', '/orders', undefined, { 'x-reader-email': email }),
  refund: (id: string) => call<Order>('POST', `/orders/${encodeURIComponent(id)}/refund`),
  fault: (service: string) => call<Fault>('GET', `/chaos/${service}`),
  setFault: (service: string, fault: Fault) => call<Fault>('POST', `/chaos/${service}`, fault),
};

export async function readJSON<T>(path: string): Promise<T | null> {
  try {
    const res = await fetch(path);
    return res.ok ? ((await res.json()) as T) : null;
  } catch {
    return null;
  }
}

export const money = (cents: number) => `$${(cents / 100).toFixed(2)}`;

// The Go services say {"error"}, Nest {"message"}, one string or several.
function reason(answer: unknown): string | undefined {
  const { message, error } = (answer ?? {}) as { message?: unknown; error?: unknown };
  const said = Array.isArray(message) ? message.join(', ') : (message ?? error);
  if (typeof said !== 'string' || !said) return undefined;
  return said[0].toUpperCase() + said.slice(1) + (/[.!?]$/.test(said) ? '' : '.');
}

function kept(store: Storage, name: string, make: () => string): string {
  const old = store.getItem(name);
  if (old) return old;
  const fresh = make();
  store.setItem(name, fresh);
  return fresh;
}

// crypto.randomUUID needs https or localhost; the demo may be opened over a
// LAN address.
function randomHex(bytes: number): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(bytes)), (b) => b.toString(16).padStart(2, '0')).join('');
}
