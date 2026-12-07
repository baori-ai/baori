import type { ReactElement, ReactNode } from 'react'

export interface SettingsSectionProps {
  readonly titleId: string
  readonly title: string
  readonly sentence: string
  readonly children: ReactNode
}

/** One section of Settings: its title and one plain sentence on the left, its choices on the right. */
export const SettingsSection = ({
  titleId,
  title,
  sentence,
  children,
}: SettingsSectionProps): ReactElement => (
  <section className="set" aria-labelledby={titleId}>
    <div>
      <h2 id={titleId}>{title}</h2>
      <p>{sentence}</p>
    </div>
    <div className="set-choices">{children}</div>
  </section>
)
