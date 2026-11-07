import type { ReactElement } from 'react'

export const FakesBadge = (): ReactElement => (
  <span className="pill" data-badge="fakes">
    fakes only, no network, no keys
  </span>
)
