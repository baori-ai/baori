import type { ReactElement } from 'react'

import type { RowBand } from '../../../diagram/journey/rows.js'

export interface PartLabelProps {
  readonly row: RowBand
}

/** A row's band behind its places and its part's name above them; the rows light in turn at the story's start. */
export const PartLabel = ({ row }: PartLabelProps): ReactElement => (
  <g className="journey-part" data-part={row.number}>
    <rect
      className="journey-part-band"
      x={row.x}
      y={row.y}
      width={row.width}
      height={row.height}
      rx={12}
    />
    <text className="journey-part-name" x={row.x + 8} y={row.y + 20}>
      {`Part ${String(row.number)} · ${row.name}`}
    </text>
  </g>
)
