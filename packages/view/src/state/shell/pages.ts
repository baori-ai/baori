/**
 * The console's destinations, reached by the address hash. The page shown is picked from this fixed list only: an
 * empty, unknown or later page's hash opens the Living view, and the hash text itself is never shown or used. Each
 * page sits in one of the sidebar's groups, in the order the sidebar draws them.
 */

export const PAGES = [
  {
    id: 'living-view',
    title: 'Living view',
    icon: 'living-view',
    hash: '#living-view',
    group: 'work',
  },
  { id: 'needs', title: 'Needs you', icon: 'inbox', hash: '#needs', group: 'work' },
  { id: 'runs', title: 'Run history', icon: 'history', hash: '#runs', group: 'work' },
  { id: 'policies', title: 'Policies', icon: 'shield', hash: '#policies', group: 'rules' },
  { id: 'learned', title: 'What Momo learned', icon: 'lesson', hash: '#learned', group: 'rules' },
  { id: 'source', title: 'Source', icon: 'code', hash: '#source', group: 'rules' },
  { id: 'controls', title: 'Controls', icon: 'sliders', hash: '#controls', group: 'system' },
  { id: 'crypto', title: 'Crypto', icon: 'key', hash: '#crypto', group: 'system' },
  { id: 'settings', title: 'Settings', icon: 'settings', hash: '#settings', group: 'system' },
] as const

export type Page = (typeof PAGES)[number]

export type PageId = Page['id']

/** The sidebar's groups: the work, the rules agents keep, and the system. */
export const GROUPS = ['work', 'rules', 'system'] as const

export type Group = (typeof GROUPS)[number]

export const FIRST_PAGE: Page = PAGES[0]

export const pageOf = (hash: string): PageId =>
  PAGES.find((page) => page.hash === hash)?.id ?? FIRST_PAGE.id

export const pageNamed = (id: PageId): Page => PAGES.find((page) => page.id === id) ?? FIRST_PAGE

/** The pages of one sidebar group, in the sidebar's order; a group with no page yet is empty. */
export const pagesIn = (group: Group): readonly Page[] =>
  PAGES.filter((page) => page.group === group)

/** The tab's title for a page, so the person and a screen reader know which page is open. */
export const documentTitle = (id: PageId): string => `${pageNamed(id).title} · Baori`
