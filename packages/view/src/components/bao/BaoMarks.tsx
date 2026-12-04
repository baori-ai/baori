import type { ReactElement } from 'react'

import type { BaoHold } from '../../hooks/story/bao-paint.js'
import { BRACKET } from './logo-paths.js'

export interface BaoMarksProps {
  readonly hold: BaoHold
}

/** The logo's core is 28 wide in its 128 frame; Bao's body is 36 wide, so the brackets scale to fit around him. */
const LOGO_SCALE = 36 / 28

/**
 * What Bao carries around him on the stage: the person's ring while they decide, the logo's brackets an AI step
 * closes in, the nap's z, the dashed ring of untrusted text, and the badge of a failure or a stop.
 */
export const BaoMarks = ({ hold }: BaoMarksProps): ReactElement => (
  <g className="bao-marks" transform="translate(0 -15.5)">
    <circle className="bao-ring" r="13" ref={hold('ring')} />
    <g className="bao-brackets" data-bao-part="brackets" ref={hold('brackets')}>
      <g transform={`scale(${String(LOGO_SCALE)}) translate(-64 -64)`}>
        <g ref={hold('bracketLeft')}>
          <path className="bao-bracket" d={BRACKET} />
        </g>
        <g ref={hold('bracketRight')}>
          <path className="bao-bracket" transform="translate(128 0) scale(-1 1)" d={BRACKET} />
        </g>
      </g>
    </g>
    <g transform="translate(16 -18)">
      <text className="bao-z" data-bao-part="z" ref={hold('z')}>
        z
      </text>
    </g>
    <circle className="dot-untrusted" data-dot-part="untrusted" r="25" />
    <g className="dot-badge" data-dot-part="badge" transform="translate(17 -15) scale(1.4)">
      <circle r="4.5" />
      <path className="dot-bang" data-dot-part="bang" d="M0 -2.6v2M0 2.2v0" />
      <rect className="dot-stop" data-dot-part="stop" x="-2" y="-2" width="4" height="4" rx="0.5" />
    </g>
  </g>
)
