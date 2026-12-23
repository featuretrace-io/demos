import { useEffect, useState } from 'react';

export type Route = { page: 'shop' } | { page: 'book'; sku: string } | { page: 'cart' } | { page: 'orders' } | { page: 'sign-in' };

function read(): Route {
  const [page, rest] = location.hash.replace(/^#\/?/, '').split('/');
  if (page === 'book' && rest) return { page, sku: decodeURIComponent(rest) };
  if (page === 'cart' || page === 'orders' || page === 'sign-in') return { page };
  return { page: 'shop' };
}

/** The page in the address after #, so that Back works and a book can be linked to. */
export function useRoute(): Route {
  const [route, setRoute] = useState(read);
  useEffect(() => {
    const onChange = () => {
      setRoute(read());
      window.scrollTo(0, 0);
    };
    window.addEventListener('hashchange', onChange);
    return () => window.removeEventListener('hashchange', onChange);
  }, []);
  return route;
}
