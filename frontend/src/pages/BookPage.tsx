import { type FormEvent, useCallback, useEffect, useState } from 'react';
import { type Answer, type BookDetails, type CartView, type Reader, money, shop } from '../api';
import { Cover } from '../Cover';

export function BookPage({ sku, reader, onCart }: { sku: string; reader: Reader | null; onCart: (cart: CartView) => void }) {
  const [got, setGot] = useState<Answer<BookDetails> | null>(null);
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null);
  const [adding, setAdding] = useState(false);

  const load = useCallback(() => shop.book(sku).then(setGot), [sku]);
  useEffect(() => void load(), [load]);

  if (!got) return <p className="quiet">Fetching it from the shelf…</p>;
  if (!got.ok) return <p className="problem">{got.status === 404 ? 'We do not have that book.' : got.error} <a href="#/">Back to the shelves</a></p>;
  const book = got.data;

  async function add() {
    setAdding(true);
    const cart = await shop.add(book.sku);
    setAdding(false);
    if (cart.ok) onCart(cart.data);
    setSaid(cart.ok ? { ok: true, text: 'It is in your cart.' } : { ok: false, text: `Not added. ${cart.error}` });
  }

  return (
    <>
      <article className="book-page">
        <Cover book={book} />
        <div>
          <h1>{book.title}</h1>
          <p className="by">
            {book.author}, {book.year}
          </p>
          <p className="blurb">{book.blurb}</p>
          <p className="price large">{money(book.priceCents)}</p>
          <p className="quiet">
            {book.left === null ? 'We cannot say how many are left.' : book.left === 0 ? 'Sold out. The shelves are refilled every minute.' : `${book.left} on the shelf`}
            {book.limited ? ', from a print run of a few' : ''}
          </p>
          <button type="button" onClick={add} disabled={adding}>
            {adding ? 'Adding…' : 'Add to cart'}
          </button>
          {said ? (
            <p className={said.ok ? 'done' : 'problem'} role="status">
              {said.text} {said.ok ? <a href="#/cart">Go to the cart</a> : null}
            </p>
          ) : null}
        </div>
      </article>

      {book.suggestions.length > 0 ? (
        <section>
          <h2>Readers of this one also took</h2>
          <ul className="books few">
            {book.suggestions.map((other) => (
              <li key={other.sku}>
                <a href={`#/book/${other.sku}`}>
                  <Cover book={other} small />
                  <span className="title">{other.title}</span>
                </a>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section className="reviews">
        <h2>
          What readers say {book.rating?.reviews ? <span className="quiet">{book.rating.stars.toFixed(1)} of 5, {book.rating.reviews} reviews</span> : null}
        </h2>
        <ul>
          {book.reviews.map((review) => (
            <li key={review.id}>
              <Stars of={review.stars} />
              <p>{review.text}</p>
              <p className="quiet">{review.reader}</p>
            </li>
          ))}
        </ul>
        <ReviewForm sku={sku} name={reader?.name ?? ''} onWritten={load} />
      </section>
    </>
  );
}

function Stars({ of }: { of: number }) {
  return (
    <span className="stars" role="img" aria-label={`${of} of 5`}>
      {'★'.repeat(of)}
      <i>{'★'.repeat(5 - of)}</i>
    </span>
  );
}

function ReviewForm({ sku, name, onWritten }: { sku: string; name: string; onWritten: () => void }) {
  const [problem, setProblem] = useState('');

  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = new FormData(form);
    const written = await shop.review(sku, {
      reader: String(data.get('reader')).trim(),
      stars: Number(data.get('stars')),
      text: String(data.get('text')).trim(),
    });
    setProblem(written.ok ? '' : `Not published. ${written.error}`);
    if (written.ok) {
      form.reset();
      onWritten();
    }
  }

  return (
    <form className="review-form" onSubmit={send}>
      <label>
        Your review
        <textarea name="text" rows={2} required maxLength={400} />
      </label>
      <div className="fields">
        <label>
          Name
          <input name="reader" defaultValue={name} required maxLength={40} />
        </label>
        <label>
          Stars
          <select name="stars" defaultValue="4">
            {[5, 4, 3, 2, 1].map((n) => (
              <option key={n}>{n}</option>
            ))}
          </select>
        </label>
        <button type="submit" className="second">
          Publish the review
        </button>
      </div>
      {problem ? <p className="problem">{problem}</p> : null}
    </form>
  );
}
