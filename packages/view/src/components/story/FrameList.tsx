import type { ReactElement } from 'react'

export interface FrameListProps {
  readonly heading: string
  readonly items: readonly string[]
}

/** A heading and its list on a frame card; nothing at all when the list is empty. */
export const FrameList = ({ heading, items }: FrameListProps): ReactElement | null =>
  items.length === 0 ? null : (
    <section className="frame-list" aria-label={heading}>
      <h3 className="frame-list-heading">{heading}</h3>
      <ul>
        {items.map((item, at) => (
          <li key={`${String(at)}-${item}`}>{item}</li>
        ))}
      </ul>
    </section>
  )
