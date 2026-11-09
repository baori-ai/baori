import type { ReactElement } from 'react'

export const FakesBadge = ({ live }: { readonly live: boolean }): ReactElement =>
  live ? (
    <span className="pill" data-badge="live-models">
      live models, real tokens, tools on fakes
    </span>
  ) : (
    <span className="pill" data-badge="fakes">
      fakes only, no network, no keys
    </span>
  )
