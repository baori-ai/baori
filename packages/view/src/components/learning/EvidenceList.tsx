import type { ReactElement } from 'react'

export interface EvidenceListProps {
  readonly items: readonly string[]
  readonly none: string
}

/** A short list of evidence lines, or the words for none. */
export const EvidenceList = ({ items, none }: EvidenceListProps): ReactElement =>
  items.length === 0 ? (
    <>{none}</>
  ) : (
    <ul className="lesson-list">
      {items.map((item) => (
        <li key={item}>{item}</li>
      ))}
    </ul>
  )
