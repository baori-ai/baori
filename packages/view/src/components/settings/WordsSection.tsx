import type { ReactElement } from 'react'

import { Choice } from '../shell/Choice.js'
import { SettingsSection } from './SettingsSection.js'
import { WordsSample } from './WordsSample.js'

export interface WordsSectionProps {
  readonly technical: boolean
  readonly onPick: (technical: boolean) => void
}

const WORDS = [
  { value: 'plain', label: 'Plain' },
  { value: 'technical', label: 'Technical' },
] as const

/** Words: plain for everyone or technical names, the same switch as the header's Technical button. */
export const WordsSection = ({ technical, onPick }: WordsSectionProps): ReactElement => (
  <SettingsSection
    titleId="settings-words"
    title="Words"
    sentence="Plain words for everyone, or the technical names developers know."
  >
    <Choice<(typeof WORDS)[number]['value']>
      labelledBy="settings-words"
      name="words"
      className="pick"
      value={technical ? 'technical' : 'plain'}
      options={WORDS}
      onPick={(words) => {
        onPick(words === 'technical')
      }}
    />
    <WordsSample technical={technical} />
  </SettingsSection>
)
