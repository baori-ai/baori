import { useMemo, type ReactElement, type ReactNode } from 'react'

import { useLook } from '../../hooks/shell/use-look.js'
import { usePage } from '../../hooks/shell/use-page.js'
import { usePageMoves } from '../../hooks/shell/use-page-moves.js'
import { guardCrypto } from '../../data/crypto/crypto-api.js'
import { useControls } from '../../hooks/controls/use-controls.js'
import { api, controlsApi, useApp } from '../../hooks/use-app.js'
import { App } from '../App.js'
import { CryptoPage } from '../crypto/CryptoPage.js'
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
import { Sidebar, type SidebarProps } from './Sidebar.js'

const cryptoApi = guardCrypto()

/** The things waiting on the person, from the plan and the run state. */
function useNeeds(model: ReturnType<typeof useApp>): ReturnType<ReturnType<typeof needsItemsFor>> {
  const { approvals, parked, runs } = model.state
  return useMemo(
    () => needsItemsFor(model.plan)(approvals, parked, runs),
    [model.plan, approvals, parked, runs],
  )
}

const consoleClass = (presenting: boolean): string =>
  presenting ? 'console is-presenting' : 'console'

const sidebarOf = (props: SidebarProps, presenting: boolean): ReactNode =>
  presenting ? null : <Sidebar {...props} />

/**
 * The standalone console: the sidebar and the page the address names. The Living view stays mounted while another
 * page shows, so its run, stream and player keep their state; Back returns to the same picture. Presenter mode shows
 * no sidebar.
 */
export const Console = (): ReactElement => {
  const model = useApp()
  const presenting = model.presenter.on
  const look = useLook()
  const page = usePage()
  const controls = useControls(controlsApi)
  const needs = useNeeds(model)
  const search = useRunSearch(api)
  const history = useRunHistory((agent) => (model.state.agent === agent ? model.plan : undefined))
  const counts = { needs: openCount(needs) }
  const waiting = useMemo(() => new Set(needs.map(({ runId }) => runId)), [needs])
  usePageMoves(page, model.story, model.state.replay)
  return (
    <div className={consoleClass(presenting)} data-console="yes">
      {sidebarOf({ page, state: model.state, look, controls: controls.read, counts }, presenting)}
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
        {page === 'crypto' ? <CryptoPage api={cryptoApi} /> : null}
        {page === 'settings' ? <SettingsPage look={look} /> : null}
      </div>
    </div>
  )
}
