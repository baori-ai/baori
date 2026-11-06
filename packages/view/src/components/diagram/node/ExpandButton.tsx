import type { ReactElement } from 'react'

export interface ExpandButtonProps {
  readonly path: string
  readonly name: string
  readonly open: boolean
  readonly onExpand: (path: string) => void
}

export const ExpandButton = ({ path, name, open, onExpand }: ExpandButtonProps): ReactElement => (
  <button
    type="button"
    className="node-expand"
    aria-label={`${open ? 'Hide' : 'Show'} the steps of ${name}`}
    aria-expanded={open}
    onClick={() => {
      onExpand(path)
    }}
  >
    {open ? '-' : '+'}
  </button>
)
