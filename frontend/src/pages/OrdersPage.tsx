import { type FormEvent, useCallback, useEffect, useState } from 'react';
import { type Answer, type Order, type Reader, money, shop } from '../api';

const STATUS: Record<Order['status'], string> = {
  paid: 'Paid, waiting for the warehouse',
  picked: 'Packed, looking for a carrier',
  shipped: 'With the carrier',
  delayed: 'Delayed: no carrier took it',
  refunded: 'Given back',
};

export function OrdersPage({ reader }: { reader: Reader | null }) {
  const [email, setEmail] = useState(() => reader?.email ?? localStorage.getItem('northline.email') ?? '');
  const [got, setGot] = useState<Answer<Order[]> | null>(null);
  const [problem, setProblem] = useState('');

  const load = useCallback(async (whose: string) => {
    if (whose) setGot(await shop.orders(whose));
  }, []);
  useEffect(() => void load(reader?.email ?? email), [reader, load]);

  // A parcel leaves within seconds: look again while one is on its way.
  const moving = got?.ok && got.data.some((order) => order.status === 'paid' || order.status === 'picked');
  useEffect(() => {
    if (!moving) return;
    const timer = setInterval(() => load(reader?.email ?? email), 2500);
    return () => clearInterval(timer);
  }, [moving, reader, email, load]);

  async function refund(id: string) {
    const back = await shop.refund(id);
    setProblem(back.ok ? '' : `Not refunded. ${back.error}`);
    load(reader?.email ?? email);
  }

  function find(e: FormEvent) {
    e.preventDefault();
    load(email.trim());
  }

  return (
    <section>
      <h1>Orders</h1>
      {reader ? null : (
        <form className="search" onSubmit={find}>
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="The email you bought with" aria-label="Email" required />
          <button type="submit">Find my orders</button>
        </form>
      )}
      {problem ? <p className="problem" role="alert">{problem}</p> : null}
      {got && !got.ok ? <p className="problem">The orders did not load. {got.error}</p> : null}
      {got?.ok && got.data.length === 0 ? <p className="quiet">No orders yet for {reader?.email ?? email}.</p> : null}
      {got?.ok ? (
        <ul className="lines orders">
          {got.data.map((order) => (
            <li key={order.id}>
              <span className="title">{order.title}</span>
              <span className={`status ${order.status}`}>
                {STATUS[order.status]}
                {order.status === 'shipped' ? ` ${order.carrier}, ${order.tracking}` : ''}
              </span>
              <span className="price">{money(order.totalCents)}</span>
              {order.status === 'refunded' ? (
                <span />
              ) : (
                <button type="button" className="plain" onClick={() => refund(order.id)} aria-label={`Refund ${order.title}`}>
                  Refund
                </button>
              )}
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
