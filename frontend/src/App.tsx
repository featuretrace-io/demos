import { FormEvent, useEffect, useState } from 'react';
import { Book, Incident, Order, Traced, checkout, listBooks, listOrders, money, searchBooks, setIncident } from './api';

const FEATURETRACE_URL = import.meta.env.VITE_FEATURETRACE_URL ?? 'http://localhost:3009';

const INCIDENTS: { id: Incident; label: string; detail: string }[] = [
  { id: 'off', label: 'Healthy', detail: 'Browsing is sampled. Checkout is kept.' },
  { id: 'payment-outage', label: 'Payment processor down', detail: 'Charges return 500. Every checkout is kept as an error.' },
  { id: 'card-declines', label: 'Cards declining', detail: 'Charges return 402. The failure mark keeps the trace.' },
  { id: 'slow-acquirer', label: 'Acquirer takes 1.5s', detail: 'The latency rule keeps the trace, and the waterfall shows the wait.' },
  { id: 'stock-contention', label: 'Warehouse lock contention', detail: 'Reservations return 409 before the card is charged.' },
  { id: 'warehouse-down', label: 'Warehouse down', detail: 'Inventory returns 500. Checkout never reaches payments.' },
  { id: 'slow-search', label: 'Search takes 1.2s', detail: 'Search is not a kept feature. Only the latency rule saves it.' },
];

interface RequestEntry {
  key: string;
  at: Date;
  feature: string;
  ok: boolean;
  status: number;
  traceId: string;
  summary: string;
}

export default function App() {
  const [books, setBooks] = useState<Book[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [requests, setRequests] = useState<RequestEntry[]>([]);
  const [sku, setSku] = useState('');
  const [query, setQuery] = useState('');
  const [incident, setIncidentState] = useState<Incident>('off');
  const [incidentError, setIncidentError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [searching, setSearching] = useState(false);
  const selected = books.find((book) => book.sku === sku) ?? books[0];

  function track(feature: string, res: Traced<unknown>, summary: string) {
    const entry = { key: res.traceId, at: new Date(), feature, ok: res.ok, status: res.status, traceId: res.traceId, summary };
    setRequests((prev) => [entry, ...prev].slice(0, 8));
  }

  async function refreshOrders() {
    const res = await listOrders();
    if (res.ok && res.data) setOrders(res.data);
  }

  useEffect(() => {
    listBooks().then((res) => {
      if (res.ok && res.data) {
        setBooks(res.data);
        setSku(res.data[0]?.sku ?? '');
      }
    });
    refreshOrders();
  }, []);

  async function onSearch(e: FormEvent) {
    e.preventDefault();
    setSearching(true);
    const res = await searchBooks(query);
    setSearching(false);
    if (res.ok && res.data) {
      const found = res.data;
      setBooks(found);
      setSku((current) => (found.some((book) => book.sku === current) ? current : (found[0]?.sku ?? '')));
      track('search-books', res, found.length === 0 ? `No matches for “${query}”` : `${found.length} matches for “${query || 'everything'}”`);
    } else {
      track('search-books', res, res.error ?? 'Search failed');
    }
  }

  async function onCheckout(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!selected) return;
    const form = new FormData(e.currentTarget);
    const email = String(form.get('email') ?? '');
    const qty = Number(form.get('qty') ?? 1);
    setSubmitting(true);
    const res = await checkout(email, selected.sku, qty);
    setSubmitting(false);
    if (res.ok && res.data) {
      track('checkout', res, `Paid ${money(res.data.totalCents)} for ${res.data.title}`);
      refreshOrders();
    } else {
      track('checkout', res, res.error ?? `Checkout failed for ${selected.title}`);
    }
  }

  async function onIncident(next: Incident) {
    setIncidentError(null);
    try {
      await setIncident(next);
      setIncidentState(next);
    } catch (err) {
      setIncidentError(err instanceof Error ? err.message : 'Could not set the incident');
    }
  }

  return (
    <div className="page">
      <header className="topbar">
        <div>
          <h1>Northline Books</h1>
          <p className="muted">Checkout crosses catalog, inventory, and payments. Browsing is noise.</p>
        </div>
        <a className="badge" href={FEATURETRACE_URL} target="_blank" rel="noreferrer">
          Observed by FeatureTrace ↗
        </a>
      </header>

      <main className="grid">
        <section className="card">
          <h2>Catalog</h2>
          <form className="search" onSubmit={onSearch}>
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search title or author"
              aria-label="Search"
            />
            <button type="submit" disabled={searching}>
              {searching ? 'Searching…' : 'Search'}
            </button>
          </form>
          {books.length === 0 ? (
            <p className="muted">No books.</p>
          ) : (
            <ul className="books">
              {books.map((book) => (
                <li key={book.sku}>
                  <button type="button" className={book.sku === selected?.sku ? 'book selected' : 'book'} onClick={() => setSku(book.sku)}>
                    <span className="name">{book.title}</span>
                    <span className="muted small">{book.author}</span>
                    <span className="price">{money(book.priceCents)}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}

          <h2 className="spaced">Checkout</h2>
          <form onSubmit={onCheckout}>
            <label>
              Email
              <input name="email" type="email" required placeholder="ada@northline.example" autoComplete="off" />
            </label>
            <label>
              Quantity
              <input name="qty" type="number" min={1} max={5} defaultValue={1} required />
            </label>
            <p className="muted small">{selected ? `${selected.title} · ${money(selected.priceCents)}` : 'Pick a book.'}</p>
            <button type="submit" disabled={submitting || !selected}>
              {submitting ? 'Placing order…' : 'Place order'}
            </button>
          </form>
        </section>

        <section className="card">
          <h2>Incident</h2>
          <p className="muted small">Applies to every request, including the load script.</p>
          <div className="faults">
            {INCIDENTS.map((item) => (
              <button
                key={item.id}
                type="button"
                className={item.id === incident ? 'fault active' : 'fault'}
                onClick={() => onIncident(item.id)}
              >
                <span>{item.label}</span>
                <span className="muted small">{item.detail}</span>
              </button>
            ))}
          </div>
          {incidentError ? <p className="fail-text">{incidentError}</p> : null}

          <h3>Recent requests</h3>
          {requests.length === 0 ? (
            <p className="muted small">Each request gets a trace id that every service logs.</p>
          ) : (
            <ul className="requests">
              {requests.map((entry) => (
                <li key={entry.key} className={entry.ok ? 'ok' : 'fail'}>
                  <div className="row">
                    <span className="status">{entry.status || 'ERR'}</span>
                    <span className="summary">{entry.summary}</span>
                    <a className="small" href={`${FEATURETRACE_URL}/?trace_id=${entry.traceId}`} target="_blank" rel="noreferrer">
                      View trace ↗
                    </a>
                  </div>
                  <div className="row small muted">
                    <span>{entry.feature}</span>
                    <span>
                      trace_id <code>{entry.traceId}</code>
                    </span>
                  </div>
                </li>
              ))}
            </ul>
          )}

          <div className="row spaced">
            <h2>Recent orders</h2>
            <button className="ghost" type="button" onClick={refreshOrders}>
              Refresh
            </button>
          </div>
          {orders.length === 0 ? (
            <p className="muted">No paid orders yet.</p>
          ) : (
            <ul className="orders">
              {orders.map((order) => (
                <li key={order.id}>
                  <div>
                    <div className="name">{order.title}</div>
                    <div className="muted small">
                      {order.email} · qty {order.qty}
                    </div>
                  </div>
                  <div className="price">{money(order.totalCents)}</div>
                </li>
              ))}
            </ul>
          )}
        </section>
      </main>
    </div>
  );
}
