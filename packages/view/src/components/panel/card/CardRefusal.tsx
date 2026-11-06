import type { ReactElement } from 'react'

export interface CardRefusalProps {
  readonly refused: string
  readonly onFreshRead: () => void
}

export const CardRefusal = ({ refused, onFreshRead }: CardRefusalProps): ReactElement => (
  <>
    <p className="said" data-refused="yes">
      {refused}
    </p>
    <button type="button" className="fresh" onClick={onFreshRead}>
      Read the values again
    </button>
  </>
)
