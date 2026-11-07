import type { ReactElement } from 'react'

import type { Receipt } from '../../state/story/receipt/receipt.js'

export interface StoryReceiptProps {
  readonly receipt: Receipt
  readonly ticket: string
}

export const StoryReceipt = ({ receipt, ticket }: StoryReceiptProps): ReactElement => (
  <section className="card story-receipt" data-card="receipt" aria-label="Receipt">
    <p className="card-eyebrow story-receipt-eyebrow">Receipt · {ticket}</p>
    <h2 className="story-receipt-headline">{receipt.headline}</h2>
    <dl className="story-receipt-rows">
      {receipt.rows.flatMap(({ label, text }) => [
        <dt key={`${label}-t`}>{label}</dt>,
        <dd key={`${label}-d`}>{text}</dd>,
      ])}
    </dl>
  </section>
)
