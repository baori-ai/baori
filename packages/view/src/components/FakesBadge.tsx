import type { ReactElement } from 'react'

import type { Reach } from '../state/view-state.js'

export interface FakesBadgeProps {
  readonly live: boolean
  readonly reach?: readonly Reach[] | undefined
}

/** What a run reaches in words: the tools and hosts a live run calls, or tools on fakes. Never a key. */
export const reachWords = (reach: readonly Reach[] = []): string =>
  reach.length === 0
    ? 'tools on fakes'
    : `live tools: ${reach.map(({ tool, hosts }) => `${tool} on ${hosts.join(', ')}`).join('; ')}`

export const FakesBadge = ({ live, reach }: FakesBadgeProps): ReactElement =>
  live ? (
    <span className="pill" data-badge={(reach ?? []).length > 0 ? 'live-tools' : 'live-models'}>
      live models, real tokens, {reachWords(reach)}
    </span>
  ) : (
    <span className="pill" data-badge="fakes">
      fakes only, no network, no keys
    </span>
  )
