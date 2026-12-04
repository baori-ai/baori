import type { ReactElement, ReactNode } from 'react'

export interface SettingRowProps {
  /** The id the row's control is labelled by. */
  readonly labelId: string
  readonly label: string
  readonly hint: string
  readonly hintId?: string
  readonly children: ReactNode
}

/** One choice of a section: its visible name and a short hint, then the control. */
export const SettingRow = ({
  labelId,
  label,
  hint,
  hintId,
  children,
}: SettingRowProps): ReactElement => (
  <div className="setrow">
    <div>
      <b id={labelId}>{label}</b>
      <small id={hintId}>{hint}</small>
    </div>
    {children}
  </div>
)
