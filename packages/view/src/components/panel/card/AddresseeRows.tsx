import type { ReactElement } from 'react'

import { addresseeRows } from '../../../state/answer.js'

export interface AddresseeRowsProps {
  readonly shows: Readonly<Record<string, unknown>>
}

export const AddresseeRows = ({ shows }: AddresseeRowsProps): ReactElement | null => {
  const rows = addresseeRows(shows)
  if (rows.length === 0) return null
  return (
    <dl className="values addressees" aria-label="Who this addresses" data-addressees="">
      {rows.flatMap((row) => [
        <dt key={`${row.label}-t`}>{row.label}</dt>,
        <dd key={`${row.label}-d`} data-addressee={row.label}>
          {row.names.length === 0 ? row.text : row.names.join(', ')}
        </dd>,
      ])}
    </dl>
  )
}
