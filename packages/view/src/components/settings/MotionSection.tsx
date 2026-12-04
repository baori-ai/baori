import type { ReactElement } from 'react'

import { MOTION_CHOICES, type MotionChoice } from '../../state/look/look.js'
import { Choice } from '../shell/Choice.js'
import { MOTION_WORDS } from '../shell/theme-words.js'
import { SettingRow } from './SettingRow.js'
import { SettingsSection } from './SettingsSection.js'
import { SettingSwitch } from './SettingSwitch.js'

export interface MotionSectionProps {
  readonly motion: MotionChoice
  readonly onPick: (motion: MotionChoice) => void
  readonly personality: boolean
  readonly onPersonality: (on: boolean) => void
}

/**
 * Movement: like the computer, full, or reduced, which keeps every step and word without the motion. Bao's
 * personality: little quirks on the way and different cheers, while the gestures that mean something stay fixed.
 */
export const MotionSection = (props: MotionSectionProps): ReactElement => (
  <SettingsSection
    titleId="settings-motion"
    title="Motion"
    sentence="Bao, the camera and the cards as a run plays."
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
        value={props.motion}
        options={MOTION_CHOICES.map((value) => ({ value, label: MOTION_WORDS[value] }))}
        onPick={props.onPick}
      />
    </SettingRow>
    <SettingRow
      labelId="settings-personality"
      hintId="settings-personality-hint"
      label="Bao’s personality"
      hint="Little quirks on the way and different cheers. The gestures that mean something never change."
    >
      <SettingSwitch
        on={props.personality}
        name="personality"
        labelId="settings-personality"
        hintId="settings-personality-hint"
        onChange={props.onPersonality}
      />
    </SettingRow>
  </SettingsSection>
)
