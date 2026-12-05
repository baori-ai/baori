import type { ReactElement } from 'react'

import type { Page, PageId } from '../../state/shell/pages.js'
import { Icon } from '../player/Icon.js'

export interface NavGroupProps {
  readonly pages: readonly Page[]
  readonly page: PageId
  /** The open count beside a page's name, as on Needs you; a page with none shows no badge. */
  readonly counts?: Readonly<Partial<Record<PageId, number>>> | undefined
}

/**
 * One group of the sidebar's pages, each a link to its hash with its icon, the current one marked. A count shows as a
 * badge hidden from readers, and a screen reader hears the link as "Needs you 2 waiting".
 */
export const NavGroup = ({ pages, page, counts = {} }: NavGroupProps): ReactElement => (
  <ul data-nav-group={pages[0]?.group}>
    {pages.map((each) => {
      const count = counts[each.id] ?? 0
      return (
        <li key={each.id}>
          <a
            href={each.hash}
            aria-current={each.id === page ? 'page' : undefined}
            data-destination={each.id}
          >
            <Icon name={each.icon} className="nav-icon" />
            {each.title}
            {count === 0 ? null : (
              <>
                <span className="nav-badge" aria-hidden="true" data-badge={count}>
                  {count}
                </span>
                <span className="sr-only">{`${String(count)} waiting`}</span>
              </>
            )}
          </a>
        </li>
      )
    })}
  </ul>
)
