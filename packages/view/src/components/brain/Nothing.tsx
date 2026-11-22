import type { ReactElement } from 'react'

/** The empty picture, and what fills it. */
export const Nothing = (): ReactElement => (
  <p data-empty="brain" className="brain-card">
    <span className="brain-kind">The picture is empty.</span>
    <span>
      Nothing has been filed yet. When intake files a happening from a connected tool, it shows
      here.
    </span>
  </p>
)
