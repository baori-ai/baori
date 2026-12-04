import { useMemo, type ReactElement } from 'react'

import { useLook } from '../../hooks/shell/use-look.js'
import { usePage } from '../../hooks/shell/use-page.js'
import { usePageMoves } from '../../hooks/shell/use-page-moves.js'
import { useControls } from '../../hooks/controls/use-controls.js'
import { controlsApi, useApp } from '../../hooks/use-app.js'
import { App } from '../App.js'
import { NeedsPage } from '../needs/NeedsPage.js'
import { SettingsPage } from '../settings/SettingsPage.js'
import { needsItems, openCount } from '../../state/needs/needs-items.js'
import { Sidebar } from './Sidebar.js'

/**
 * The standalone console: the sidebar and the page the address names. The Living view stays mounted while another
 * page shows, so its run, stream and player keep their state; Back returns to the same picture.
 */
export const Console = (): ReactElement => {
  const model = useApp()
  const look = useLook()
  const page = usePage()
  const controls = useControls(controlsApi)
  const { approvals, parked, runs } = model.state
  const needs = useMemo(() => needsItems(approvals, parked, runs), [approvals, parked, runs])
  usePageMoves(page, model.story, model.state.replay)
  return (
    <div className="console" data-console="yes">
      <Sidebar
        page={page}
        state={model.state}
        look={look}
        controls={controls.read}
        counts={{ needs: openCount(needs) }}
      />
      <div className="console-pages">
        <div className="console-page" data-page="living-view" hidden={page !== 'living-view'}>
          <App model={model} controls={controls} />
        </div>
        {page === 'needs' ? <NeedsPage model={model} items={needs} /> : null}
        {page === 'settings' ? <SettingsPage look={look} /> : null}
      </div>
    </div>
  )
}
