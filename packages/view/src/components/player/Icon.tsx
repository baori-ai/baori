import type { ReactElement } from 'react'

const PATHS = {
  previous: 'M18 6 10 12l8 6V6ZM6 6v12',
  next: 'M6 6l8 6-8 6V6ZM18 6v12',
  play: 'M8 5.5v13l10.5-6.5L8 5.5Z',
  pause: 'M7 5h3.5v14H7zM13.5 5H17v14h-3.5z',
  present: 'M4 9V5h4M20 9V5h-4M4 15v4h4M20 15v4h-4',
} as const

export type IconName = keyof typeof PATHS

export const Icon = ({ name }: { readonly name: IconName }): ReactElement => (
  <svg
    className="player-icon"
    viewBox="0 0 24 24"
    aria-hidden="true"
    focusable="false"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.8"
    strokeLinecap="round"
    strokeLinejoin="round"
  >
    <path d={PATHS[name]} />
  </svg>
)
