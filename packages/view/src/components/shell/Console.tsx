import { useMemo, type ReactElement } from 'react'

import { useLook } from '../../hooks/shell/use-look.js'
import { usePage } from '../../hooks/shell/use-page.js'
import { usePageMoves } from '../../hooks/shell/use-page-moves.js'
import { useControls } from '../../hooks/controls/use-controls.js'
import { api, controlsApi, useApp } from '../../hooks/use-app.js'
import { App } from '../App.js'
import { ControlsPage } from '../controls/page/ControlsPage.js'
import { LearnedPage } from '../learning/page/LearnedPage.js'
import { NeedsPage } from '../needs/NeedsPage.js'
import { PoliciesPage } from '../policies/PoliciesPage.js'
import { RunHistoryPage } from '../runs/RunHistoryPage.js'
import { useRunSearch } from '../runs/use-run-search.js'
import { useRunHistory } from '../../hooks/runs/use-run-history.js'
import { SettingsPage } from '../settings/SettingsPage.js'
import { SourcePage } from '../source/SourcePage.js'
import { needsItemsFor, openCount } from '../../state/needs/needs-items.js'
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
  const words = useMemo(() => needsItemsFor(model.plan), [model.plan])
  const needs = useMemo(() => words(approvals, parked, runs), [words, approvals, parked, runs])
  const search = useRunSearch(api)
  const history = useRunHistory((agent) => (model.state.agent === agent ? model.plan : undefined))
  const waiting = useMemo(() => new Set(needs.map(({ runId }) => runId)), [needs])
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
        {page === 'runs' ? (
          <RunHistoryPage model={model} search={search} history={history} waiting={waiting} />
        ) : null}
        {page === 'policies' ? <PoliciesPage state={model.state} /> : null}
        {page === 'learned' ? (
          <LearnedPage waiting={needs.filter(({ kind }) => kind === 'lesson').length} />
        ) : null}
        {page === 'source' ? <SourcePage state={model.state} /> : null}
        {page === 'controls' ? <ControlsPage controls={controls} keyModel={model.key} /> : null}
        {page === 'settings' ? <SettingsPage look={look} /> : null}
      </div>
    </div>
  )
}
