import { useRef, type ReactElement } from 'react'

import type { Controls } from '@baori/contract'

import type { LookModel } from '../../hooks/shell/use-look.js'
import { useSideFocus } from '../../hooks/shell/use-side-focus.js'
import { THEME_CHOICES } from '../../state/look/look.js'
import { GROUPS, pagesIn, type PageId } from '../../state/shell/pages.js'
import { runtimeLine } from '../../state/shell/workspace-words.js'
import type { ViewState } from '../../state/view-state.js'
import { Choice } from './Choice.js'
import { GuardState } from './GuardState.js'
import { Lockup } from './Lockup.js'
import { NavGroup } from './NavGroup.js'
import { WorkspaceCard } from './WorkspaceCard.js'
import { THEME_WORDS } from './theme-words.js'

export interface SidebarProps {
  readonly page: PageId
  readonly state: Pick<ViewState, 'mode' | 'models'>
  readonly look: LookModel
  /** The one shared controls read, for the guard state in the footer. */
  readonly controls?: Controls | undefined
  /** The open counts beside page names, as the Needs you badge. */
  readonly counts?: Readonly<Partial<Record<PageId, number>>> | undefined
}

/**
 * The console's sidebar: the lockup, where it runs, each page as a link with an icon in its group, then the guard
 * state, the theme and the runtime.
 */
export const Sidebar = ({ page, state, look, controls, counts }: SidebarProps): ReactElement => {
  const side = useRef<HTMLElement>(null)
  useSideFocus(side)
  return (
    <aside ref={side} className="console-side" aria-label="Console" data-sidebar="yes">
      <Lockup />
      <WorkspaceCard state={state} />
      <nav className="console-nav" aria-label="Pages">
        {GROUPS.filter((group) => pagesIn(group).length > 0).map((group) => (
          <NavGroup key={group} pages={pagesIn(group)} page={page} counts={counts} />
        ))}
      </nav>
      <p className="sr-only" aria-live="polite" data-said="needs">
        {counts?.needs === undefined || counts.needs === 0
          ? ''
          : `${String(counts.needs)} waiting for you`}
      </p>
      <div className="console-foot">
        <GuardState read={controls} />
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
}
