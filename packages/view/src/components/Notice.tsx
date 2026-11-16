import type { ReactElement } from 'react'

export interface NoticeProps {
  readonly tone: 'attention' | 'info' | 'danger'
  readonly text: string
}

export const Notice = ({ tone, text }: NoticeProps): ReactElement => (
  <p className={`notice notice-${tone}`} data-notice={tone}>
    {text}
  </p>
)
