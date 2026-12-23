import { type FormEvent, useEffect, useState } from 'react';
import { type Answer, type Book, money, shop } from '../api';
import { Cover } from '../Cover';

const SHELVES = ['fantasy', 'science-fiction', 'classics', 'mystery', 'history', 'essays'];

export function ShopPage() {
  const [found, setFound] = useState<Answer<Book[]> | null>(null);
  const [query, setQuery] = useState('');
  const [searched, setSearched] = useState('');
  const [shelf, setShelf] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    shop.books().then(setFound);
  }, []);

  async function search(e: FormEvent) {
    e.preventDefault();
    const q = query.trim();
    setBusy(true);
    setFound(q ? await shop.search(q) : await shop.books());
    setSearched(q);
    setBusy(false);
  }

  const books = found?.ok ? found.data.filter((book) => !shelf || book.genre === shelf) : [];
  return (
    <>
      <form className="search" role="search" onSubmit={search}>
        <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="A title, an author, a genre" aria-label="Search the books" />
        <button type="submit" disabled={busy}>
          {busy ? 'Searching…' : 'Search'}
        </button>
      </form>
      <div className="shelves" role="group" aria-label="Shelves">
        {['', ...SHELVES].map((name) => (
          <button key={name} type="button" className="shelf" aria-pressed={shelf === name} onClick={() => setShelf(name)}>
            {name ? name.replace('-', ' ') : 'every shelf'}
          </button>
        ))}
      </div>
      {found && !found.ok ? <p className="problem">The shelves did not load. {found.error}</p> : null}
      {found?.ok && books.length === 0 ? (
        <p className="quiet">{searched ? `Nothing here matches “${searched}”. Try an author, or another shelf.` : 'This shelf is empty.'}</p>
      ) : null}
      <ul className="books" aria-busy={busy}>
        {books.map((book) => (
          <li key={book.sku}>
            <a href={`#/book/${book.sku}`}>
              <Cover book={book} />
              <span className="title">{book.title}</span>
              <span className="quiet">{book.author}</span>
              <span className="price">
                {money(book.priceCents)}
                {book.limited ? <em>limited edition</em> : null}
              </span>
            </a>
          </li>
        ))}
      </ul>
    </>
  );
}
