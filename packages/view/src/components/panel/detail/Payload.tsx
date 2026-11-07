import type { ReactElement } from 'react'

import { valueText } from '../../../state/selectors.js'

export interface PayloadProps {
  readonly label: string
  readonly value: unknown
}

export const Payload = ({ label, value }: PayloadProps): ReactElement => (
  <div className="fact">
    <span className="panel-word">{label}</span>
    <pre className="payload">{valueText(value)}</pre>
  </div>
)
