import type { ReactElement } from 'react'

export interface FactProps {
  readonly label: string
  readonly value: string
  readonly mono?: boolean | undefined
}

export const Fact = ({ label, value, mono }: FactProps): ReactElement => (
  <div className="fact">
    <span className="panel-word">{label}</span>
    <span className={mono === true ? 'mono' : ''}>{value}</span>
  </div>
)
