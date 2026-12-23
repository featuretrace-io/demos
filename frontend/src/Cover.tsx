import type { Book } from './api';

// A cover without a picture: the genre gives the colours and the drawing, the
// sku where the horizon runs. No two books of a genre are quite alike.
const DRAWINGS: Record<string, (at: number) => React.ReactNode> = {
  fantasy: (at) => (
    <>
      <circle cx={60 + at} cy="146" r="28" />
      <path d={`M0 ${212 + at / 3} q50 -40 100 0 t100 0 V300 H0Z`} />
    </>
  ),
  'science-fiction': (at) => (
    <g fill="none" stroke="currentColor" strokeWidth="3">
      <circle cx="100" cy="180" r={20 + at / 4} />
      <circle cx="100" cy="180" r={40 + at / 4} />
      <circle cx="100" cy="180" r={60 + at / 4} />
      <circle cx="100" cy={140 - at / 4} r="8" fill="currentColor" transform={`rotate(${at * 6} 100 180)`} />
    </g>
  ),
  classics: (at) => (
    <>
      <rect x="22" y={154 - at / 3} width="156" height="6" />
      <rect x="22" y={168 - at / 3} width="156" height="2" />
      <path d={`M100 ${184 - at / 3} l${24 + at / 4} 34 l${-24 - at / 4} 34 l${-24 - at / 4} -34Z`} />
    </>
  ),
  mystery: (at) => (
    <>
      <path d={`M${40 + at} 300 L${100 + at / 2} 150 L200 232 V300Z`} />
      <circle cx={100 + at / 2} cy="142" r="17" />
    </>
  ),
  history: (at) => (
    <>
      {[0, 1, 2, 3, 4].map((i) => (
        <rect key={i} x={22 + i * 32} y={250 - ((i * 37 + at * 2) % 96)} width="22" height="100" />
      ))}
    </>
  ),
  essays: (at) => (
    <>
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <rect key={i} x="22" y={150 + i * 17} width={i === 5 ? 60 + at : 156 - ((i * 23 + at) % 40)} height="5" />
      ))}
    </>
  ),
};

export function Cover({ book, small }: { book: Pick<Book, 'sku' | 'title' | 'author' | 'genre'>; small?: boolean }) {
  const at = (Number(book.sku.replace(/\D/g, '')) * 7) % 60;
  return (
    <div className={`cover ${book.genre}${small ? ' small' : ''}`} aria-hidden="true">
      <svg viewBox="0 0 200 300" preserveAspectRatio="none" fill="currentColor">
        {(DRAWINGS[book.genre] ?? DRAWINGS.essays)(at)}
      </svg>
      <span className="cover-title">{book.title}</span>
      <span className="cover-author">{book.author}</span>
    </div>
  );
}
