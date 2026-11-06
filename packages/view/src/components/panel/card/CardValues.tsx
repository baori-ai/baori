import type { ReactElement } from 'react'

import { fieldText } from '../../../state/answer.js'

export interface CardValuesProps {
  readonly values: Readonly<Record<string, unknown>>
}

export const CardValues = ({ values }: CardValuesProps): ReactElement => (
  <dl className="values">
    {Object.entries(values).flatMap(([field, value]) => [
      <dt key={`${field}-t`}>{field}</dt>,
      <dd key={`${field}-d`}>{fieldText(value)}</dd>,
    ])}
  </dl>
)
