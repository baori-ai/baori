import type { ReactElement } from 'react'

import type { Hold } from '../../../hooks/use-dot.js'

export interface DotGlassProps {
  readonly hold: Hold
  readonly at: number
  readonly clip: string
}

export const DotGlass = ({ hold, at, clip }: DotGlassProps): ReactElement => (
  <g className="dot" data-dot={at} ref={hold('roots', at)}>
    <circle className="dot-ring" r="7" ref={hold('rings', at)} />
    <g ref={hold('bodies', at)}>
      <circle className="dot-shadow" cy="1.5" r="6.5" />
      <circle className="dot-glass" r="7" />
      <clipPath id={clip}>
        <circle r="6.2" />
      </clipPath>
      <g clipPath={`url(#${clip})`}>
        <rect className="dot-water" x="-9" y="-7" width="18" height="16" ref={hold('waters', at)} />
      </g>
      <circle className="dot-rim" r="7" />
      <circle className="dot-glint" cx="-2.6" cy="-3" r="1.3" />
    </g>
  </g>
)
