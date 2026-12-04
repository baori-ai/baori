import type { ReactElement } from 'react'

import { MOTION_CHOICES, type MotionChoice } from '../../state/look/look.js'
import { Choice } from '../shell/Choice.js'
import { MOTION_WORDS } from '../shell/theme-words.js'
import { SettingRow } from './SettingRow.js'
import { SettingsSection } from './SettingsSection.js'

export interface MotionSectionProps {
  readonly motion: MotionChoice
  readonly onPick: (motion: MotionChoice) => void
}

/** Movement: like the computer, full, or reduced, which keeps every step and word without the motion. */
export const MotionSection = ({ motion, onPick }: MotionSectionProps): ReactElement => (
  <SettingsSection
    titleId="settings-motion"
    title="Motion"
    sentence="The moving dot, the camera and the cards as a run plays."
  >
    <SettingRow
      labelId="settings-movement"
      label="Movement"
      hint="Reduced keeps every step and word, without the motion."
    >
      <Choice
        labelledBy="settings-movement"
        name="movement"
        className="pick"
        value={motion}
        options={MOTION_CHOICES.map((value) => ({ value, label: MOTION_WORDS[value] }))}
        onPick={onPick}
      />
    </SettingRow>
  </SettingsSection>
)
