import { type FormEvent, useState } from 'react';
import { type CartView, type Order, type Reader, money, shop } from '../api';

// Test cards, by how they end. Nobody types a real one here.
const CARDS = [
  { name: 'Visa ending in 4242', brand: 'visa', last4: '4242', ends: 'goes through' },
  { name: 'Mastercard ending in 5454', brand: 'mastercard', last4: '5454', ends: 'goes through' },
  { name: 'Amex ending in 3005', brand: 'amex', last4: '3005', ends: 'goes through' },
  { name: 'Visa ending in 0002', brand: 'visa', last4: '0002', ends: 'is declined' },
  { name: 'Mastercard ending in 9995', brand: 'mastercard', last4: '9995', ends: 'has no money on it' },
  { name: 'Amex ending in 0069', brand: 'amex', last4: '0069', ends: 'has expired' },
  { name: 'Visa ending in 6666', brand: 'visa', last4: '6666', ends: 'is refused by the risk rules' },
];

const PROMOS = [
  ['WELCOME10', '10% off'],
  ['GOLD20', '20% off for gold readers'],
  ['SUMMER25', 'ended in September'],
];

interface Props {
  cart: CartView;
  reader: Reader | null;
  onCart: (cart: CartView) => void;
  onPaid: () => void;
}

export function CartPage({ cart, reader, onCart, onPaid }: Props) {
  const [paying, setPaying] = useState(false);
  const [problem, setProblem] = useState('');
  const [bought, setBought] = useState<Order | null>(null);
  const [promo, setPromo] = useState('');

  async function remove(sku: string) {
    const left = await shop.remove(sku);
    if (left.ok) onCart(left.data);
    else setProblem(`Still in the cart. ${left.error}`);
  }

  async function pay(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const card = CARDS[Number(form.get('card'))];
    const email = reader?.email ?? String(form.get('email'));
    setPaying(true);
    setProblem('');
    const order = await shop.checkout({
      items: cart.items.map(({ sku, qty }) => ({ sku, qty })),
      card: { brand: card.brand, last4: card.last4 },
      ...(reader ? {} : { email }),
      ...(promo.trim() ? { promo: promo.trim() } : {}),
    });
    setPaying(false);
    if (!order.ok) {
      setProblem(`No order was made. ${order.error}`);
      return;
    }
    localStorage.setItem('northline.email', email);
    setBought(order.data);
    onPaid();
  }

  if (bought) {
    return (
      <section className="receipt" role="status">
        <h1>Thank you. It is on its way.</h1>
        <p>
          {bought.title}, {money(bought.totalCents)}
          {bought.discountCents > 0 ? `, ${money(bought.discountCents)} off with ${bought.promo}` : ''}.
        </p>
        <p className="quiet">The warehouse packs it in a few seconds.</p>
        <p>
          <a href="#/orders">Follow the parcel</a> or <a href="#/">keep looking</a>
        </p>
      </section>
    );
  }

  if (cart.items.length === 0) {
    return (
      <section>
        <h1>Your cart is empty</h1>
        <p>
          <a href="#/">Look at the shelves</a>
        </p>
      </section>
    );
  }

  return (
    <section className="cart-page">
      <div>
        <h1>Your cart</h1>
        <ul className="lines">
          {cart.items.map((item) => (
            <li key={item.sku}>
              <a href={`#/book/${item.sku}`}>{item.title}</a>
              <span className="quiet">{item.qty > 1 ? `${item.qty} copies` : '1 copy'}</span>
              <span className="price">{money(item.priceCents * item.qty)}</span>
              <button type="button" className="plain" onClick={() => remove(item.sku)} aria-label={`Remove ${item.title}`}>
                Remove
              </button>
            </li>
          ))}
        </ul>
        <p className="total">
          Total <b>{money(cart.totalCents)}</b>
        </p>
      </div>
      <form className="pay" onSubmit={pay}>
        <h2>Pay</h2>
        {reader ? (
          <p className="quiet">As {reader.email}</p>
        ) : (
          <label>
            Email
            <input name="email" type="email" required defaultValue={localStorage.getItem('northline.email') ?? 'guest@mail.example'} />
          </label>
        )}
        <label>
          Card
          <select name="card">
            {CARDS.map((card, i) => (
              <option key={card.name} value={i}>
                {card.name}: {card.ends}
              </option>
            ))}
          </select>
        </label>
        <label>
          Promo code
          <input value={promo} onChange={(e) => setPromo(e.target.value.toUpperCase())} autoComplete="off" />
        </label>
        <p className="promos">
          {PROMOS.map(([code, what]) => (
            <button key={code} type="button" className="plain" onClick={() => setPromo(code)}>
              {code}
              <span className="quiet">{what}</span>
            </button>
          ))}
        </p>
        <button type="submit" disabled={paying}>
          {paying ? 'Paying…' : 'Pay for the books'}
        </button>
        {problem ? (
          <p className="problem" role="alert">
            {problem}
          </p>
        ) : null}
      </form>
    </section>
  );
}
