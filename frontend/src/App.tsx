import { useCallback, useEffect, useState } from 'react';
import { type CartView, type Reader, callAs, readJSON, shop } from './api';
import { Backstage } from './Backstage';
import { BookPage } from './pages/BookPage';
import { CartPage } from './pages/CartPage';
import { OrdersPage } from './pages/OrdersPage';
import { ShopPage } from './pages/ShopPage';
import { SignInPage } from './pages/SignInPage';
import { useRoute } from './useRoute';

const READER = 'northline.reader';
const EMPTY: CartView = { items: [], totalCents: 0 };

function whoWasHere(): Reader | null {
  try {
    const reader = JSON.parse(sessionStorage.getItem(READER) ?? 'null') as Reader | null;
    callAs(reader);
    return reader;
  } catch {
    return null;
  }
}

export default function App() {
  const route = useRoute();
  const [reader, setReader] = useState(whoWasHere);
  const [cart, setCart] = useState(EMPTY);
  const [dashboard, setDashboard] = useState('');
  const [backstage, setBackstage] = useState(() => window.matchMedia('(min-width: 1180px)').matches);

  useEffect(() => {
    readJSON<{ dashboard: string }>('/config.json').then((config) => setDashboard(config?.dashboard.replace(/\/$/, '') ?? ''));
  }, []);

  const refreshCart = useCallback(async () => {
    const got = await shop.cart();
    if (got.ok) setCart(got.data);
  }, []);
  useEffect(() => void refreshCart(), [refreshCart]);

  function signedIn(next: Reader | null) {
    callAs(next);
    if (next) sessionStorage.setItem(READER, JSON.stringify(next));
    else sessionStorage.removeItem(READER);
    setReader(next);
  }

  async function signOut() {
    await shop.signOut();
    signedIn(null);
  }

  const books = cart.items.reduce((sum, item) => sum + item.qty, 0);
  return (
    <div className={backstage ? 'with-backstage' : ''}>
      <div className="front">
        <header className="top">
          <a className="logo" href="#/">
            Northline <span>Books</span>
          </a>
          <nav aria-label="Shop">
            <a href="#/orders" aria-current={route.page === 'orders' ? 'page' : undefined}>
              Orders
            </a>
            {reader ? (
              <button type="button" className="plain" onClick={signOut} title={reader.email}>
                Sign out {reader.name}
                {reader.tier === 'gold' ? <span className="gold">gold</span> : null}
              </button>
            ) : (
              <a href="#/sign-in" aria-current={route.page === 'sign-in' ? 'page' : undefined}>
                Sign in
              </a>
            )}
            <a className="cart-link" href="#/cart" aria-current={route.page === 'cart' ? 'page' : undefined}>
              Cart <b>{books}</b>
            </a>
            <button type="button" className="counter-toggle" aria-expanded={backstage} onClick={() => setBackstage(!backstage)}>
              Behind the counter
            </button>
          </nav>
        </header>
        <main>
          {route.page === 'shop' ? <ShopPage /> : null}
          {route.page === 'book' ? <BookPage key={route.sku} sku={route.sku} reader={reader} onCart={setCart} /> : null}
          {route.page === 'cart' ? <CartPage cart={cart} reader={reader} onCart={setCart} onPaid={refreshCart} /> : null}
          {route.page === 'orders' ? <OrdersPage reader={reader} /> : null}
          {route.page === 'sign-in' ? <SignInPage onSignIn={signedIn} /> : null}
        </main>
      </div>
      {backstage ? <Backstage dashboard={dashboard} onClose={() => setBackstage(false)} /> : null}
    </div>
  );
}
