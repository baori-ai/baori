/**
 * The console's destinations, reached by the address hash. The page shown is picked from this fixed list only: an
 * empty, unknown or later page's hash opens the Living view, and the hash text itself is never shown or used.
 */

export const PAGES = [
  { id: 'living-view', title: 'Living view', icon: 'living-view', hash: '#living-view' },
  { id: 'settings', title: 'Settings', icon: 'settings', hash: '#settings' },
] as const

export type Page = (typeof PAGES)[number]

export type PageId = Page['id']

export const FIRST_PAGE: Page = PAGES[0]

export const pageOf = (hash: string): PageId =>
  PAGES.find((page) => page.hash === hash)?.id ?? FIRST_PAGE.id

export const pageNamed = (id: PageId): Page => PAGES.find((page) => page.id === id) ?? FIRST_PAGE

/** The tab's title for a page, so the person and a screen reader know which page is open. */
export const documentTitle = (id: PageId): string => `${pageNamed(id).title} · Baori`
