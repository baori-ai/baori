import type { ReactElement } from 'react'

const TERRACE =
  'M55.5 0H20C8.954 0 0 8.954 0 20V55.5Q0 57 1.5 57H16.5Q18 57 18 55.5V26C18 21.582 21.582 18 26 18H55.5Q57 18 57 16.5V1.5Q57 0 55.5 0Z'
const BRACKET =
  'M52.5 34H39C34.029 34 30 38.029 30 43V85C30 89.971 34.029 94 39 94H52.5Q54 94 54 92.5V84.5Q54 83 52.5 83H45Q41 83 41 79V49Q41 45 45 45H52.5Q54 45 54 43.5V35.5Q54 34 52.5 34Z'
const CORE =
  'M57 51H71Q78 51 78 58V70Q78 77 71 77H57Q50 77 50 70V58Q50 51 57 51Z M56 60V67Q56 68 57 68H60Q61 68 61 67V60Q61 59 60 59H57Q56 59 56 60Z M67 60V67Q67 68 68 68H71Q72 68 72 67V60Q72 59 71 59H68Q67 59 67 60Z'
const TURNS = [0, 90, 180, 270] as const

/** The Baori A1 lockup from developer kit 1.0: the agent-core mark, unchanged, beside the word Baori. */
export const Lockup = (): ReactElement => (
  <p className="lockup" data-lockup="yes">
    <svg className="lockup-mark" viewBox="0 0 128 128" aria-hidden="true" focusable="false">
      <g fill="currentColor">
        {TURNS.map((turn) => (
          <path key={turn} transform={`rotate(${String(turn)} 64 64)`} d={TERRACE} />
        ))}
        <path d={BRACKET} />
        <path transform="translate(128 0) scale(-1 1)" d={BRACKET} />
        <path fillRule="evenodd" d={CORE} />
      </g>
    </svg>
    Baori
  </p>
)
