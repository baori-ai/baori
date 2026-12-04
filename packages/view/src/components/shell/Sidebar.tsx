import type { ReactElement } from 'react'

import type { LookModel } from '../../hooks/shell/use-look.js'
import { THEME_CHOICES } from '../../state/look/look.js'
import { PAGES, type PageId } from '../../state/shell/pages.js'
import { runtimeLine } from '../../state/shell/workspace-words.js'
import type { ViewState } from '../../state/view-state.js'
import { Icon } from '../player/Icon.js'
import { Choice } from './Choice.js'
import { Lockup } from './Lockup.js'
import { WorkspaceCard } from './WorkspaceCard.js'
import { THEME_WORDS } from './theme-words.js'

export interface SidebarProps {
  readonly page: PageId
  readonly state: Pick<ViewState, 'mode' | 'models'>
  readonly look: LookModel
}

/** The console's sidebar: the lockup, where it runs, each page as a link with an icon, the theme and the runtime. */
export const Sidebar = ({ page, state, look }: SidebarProps): ReactElement => (
  <aside className="console-side" aria-label="Console" data-sidebar="yes">
    <Lockup />
    <WorkspaceCard state={state} />
    <nav className="console-nav" aria-label="Pages">
      <ul>
        {PAGES.map((each) => (
          <li key={each.id}>
            <a
              href={each.hash}
              aria-current={each.id === page ? 'page' : undefined}
              data-destination={each.id}
            >
              <Icon name={each.icon} className="nav-icon" />
              {each.title}
            </a>
          </li>
        ))}
      </ul>
    </nav>
    <div className="console-foot">
      <span className="seg-label" id="sidebar-theme">
        Theme
      </span>
      <Choice
        labelledBy="sidebar-theme"
        name="sidebar-theme"
        className="seg"
        options={THEME_CHOICES.map((value) => ({ value, label: THEME_WORDS[value] }))}
        value={look.theme}
        onPick={look.pickTheme}
      />
      <p className="runtime" data-runtime="yes">
        {runtimeLine(state)}
      </p>
    </div>
  </aside>
)
