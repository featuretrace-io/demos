export interface CatalogBook {
  sku: string;
  title: string;
  author: string;
  genre: Genre;
  year: number;
  priceCents: number;
  /** A small print run: it sells out between refills. */
  limited?: boolean;
  blurb: string;
}

export type Genre = 'fantasy' | 'science-fiction' | 'classics' | 'mystery' | 'history' | 'essays';

/** The shop's catalog. Inventory and the load script learn the books from the API. */
export const CATALOG: CatalogBook[] = [
  { sku: 'NL-014', title: 'The Shipping News', author: 'E. Annie Proulx', genre: 'classics', year: 1993, priceCents: 1699, blurb: 'A newspaperman starts over on the coast of Newfoundland.' },
  { sku: 'NL-022', title: 'The Left Hand of Darkness', author: 'Ursula K. Le Guin', genre: 'science-fiction', year: 1969, priceCents: 1499, blurb: 'An envoy alone on a winter planet.' },
  { sku: 'NL-031', title: 'The Lathe of Heaven', author: 'Ursula K. Le Guin', genre: 'science-fiction', year: 1971, priceCents: 1399, blurb: 'A man whose dreams rewrite the world.' },
  { sku: 'NL-044', title: 'Kindred', author: 'Octavia E. Butler', genre: 'science-fiction', year: 1979, priceCents: 1599, blurb: 'Pulled back in time to a Maryland plantation.' },
  { sku: 'NL-058', title: 'The Dispossessed', author: 'Ursula K. Le Guin', genre: 'science-fiction', year: 1974, priceCents: 1799, blurb: 'A physicist between two worlds that will not speak.' },
  { sku: 'NL-063', title: 'Circe', author: 'Madeline Miller', genre: 'fantasy', year: 2018, priceCents: 1899, blurb: 'The witch of Aiaia tells it herself.' },
  { sku: 'NL-071', title: 'Piranesi', author: 'Susanna Clarke', genre: 'fantasy', year: 2020, priceCents: 1649, blurb: 'A house of endless halls, and the sea inside it.' },
  { sku: 'NL-088', title: 'The Overstory', author: 'Richard Powers', genre: 'classics', year: 2018, priceCents: 1999, blurb: 'Nine strangers, summoned by trees.' },
  { sku: 'NL-092', title: 'A Wizard of Earthsea', author: 'Ursula K. Le Guin', genre: 'fantasy', year: 1968, priceCents: 1299, blurb: 'A boy, a shadow, and its true name.' },
  { sku: 'NL-101', title: 'Jonathan Strange & Mr Norrell', author: 'Susanna Clarke', genre: 'fantasy', year: 2004, priceCents: 2299, blurb: 'Magic returns to England, with footnotes.' },
  { sku: 'NL-107', title: 'The Song of Achilles', author: 'Madeline Miller', genre: 'fantasy', year: 2011, priceCents: 1749, blurb: 'Patroclus on the road to Troy.' },
  { sku: 'NL-115', title: 'Middlemarch', author: 'George Eliot', genre: 'classics', year: 1871, priceCents: 1199, blurb: 'A provincial town and everyone in it.' },
  { sku: 'NL-123', title: 'Beloved', author: 'Toni Morrison', genre: 'classics', year: 1987, priceCents: 1599, blurb: 'A house on Bluestone Road, and who comes back to it.' },
  { sku: 'NL-130', title: 'Mrs Dalloway', author: 'Virginia Woolf', genre: 'classics', year: 1925, priceCents: 1099, blurb: 'One day in June, and a party in the evening.' },
  { sku: 'NL-138', title: 'Gaudy Night', author: 'Dorothy L. Sayers', genre: 'mystery', year: 1935, priceCents: 1449, blurb: 'Poison letters in an Oxford college.' },
  { sku: 'NL-146', title: 'The Daughter of Time', author: 'Josephine Tey', genre: 'mystery', year: 1951, priceCents: 1349, blurb: 'A detective in a hospital bed reopens a royal murder.' },
  { sku: 'NL-152', title: 'In the Woods', author: 'Tana French', genre: 'mystery', year: 2007, priceCents: 1599, blurb: 'Two cases, one wood, twenty years apart.' },
  { sku: 'NL-160', title: 'The Name of the Rose', author: 'Umberto Eco', genre: 'mystery', year: 1980, priceCents: 1899, blurb: 'Monks are dying around a library nobody may enter.' },
  { sku: 'NL-171', title: 'The Guns of August', author: 'Barbara W. Tuchman', genre: 'history', year: 1962, priceCents: 2099, blurb: 'The first month of the First World War.' },
  { sku: 'NL-179', title: 'SPQR', author: 'Mary Beard', genre: 'history', year: 2015, priceCents: 2199, blurb: 'A thousand years of Rome, and what we got wrong.' },
  { sku: 'NL-184', title: 'The Warmth of Other Suns', author: 'Isabel Wilkerson', genre: 'history', year: 2010, priceCents: 2399, blurb: 'Three lives inside the Great Migration.' },
  { sku: 'NL-193', title: 'A Room of One’s Own', author: 'Virginia Woolf', genre: 'essays', year: 1929, priceCents: 999, blurb: 'Money, a door that locks, and the books not written.' },
  { sku: 'NL-201', title: 'Braiding Sweetgrass', author: 'Robin Wall Kimmerer', genre: 'essays', year: 2013, priceCents: 1849, blurb: 'A botanist on what plants teach.' },
  { sku: 'NL-900', title: 'Northline Letterpress: Six Stories', author: 'Various', genre: 'essays', year: 2026, priceCents: 7900, limited: true, blurb: 'Hand-set, numbered, and gone by the afternoon.' },
];

/** Reviews the shop opens with: who wrote them, and how they are spread. */
export const FIRST_REVIEWS: { reader: string; stars: number; text: string }[] = [
  { reader: 'Ada', stars: 5, text: 'Read it in two sittings.' },
  { reader: 'Linus', stars: 4, text: 'Slow start, then I missed my stop.' },
  { reader: 'Grace', stars: 5, text: 'I have given away three copies.' },
  { reader: 'Edsger', stars: 2, text: 'Too many characters.' },
  { reader: 'Margaret', stars: 4, text: 'Better the second time.' },
  { reader: 'Alan', stars: 3, text: 'The middle sags.' },
];
