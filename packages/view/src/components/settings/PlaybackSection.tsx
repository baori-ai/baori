import type { ReactElement } from 'react'

import type { PlayerSettings } from '../../state/story/player/settings.js'
import { SettingRow } from './SettingRow.js'
import { SettingsSection } from './SettingsSection.js'
import { SettingSwitch } from './SettingSwitch.js'
import { SpeedChoice } from './SpeedChoice.js'

export interface PlaybackSectionProps {
  readonly player: PlayerSettings
  readonly onChange: (patch: Partial<PlayerSettings>) => void
}

/** Speed and Real time, the same ones the player bar keeps: they apply from the next play. */
export const PlaybackSection = ({ player, onChange }: PlaybackSectionProps): ReactElement => (
  <SettingsSection
    titleId="settings-playback"
    title="Playback"
    sentence="How the Living view plays a run. Speed and Real time apply from the next play; the player bar changes the play you are watching."
  >
    <SettingRow
      labelId="settings-speed"
      label="Speed"
      hint="You can still change it while watching."
    >
      <SpeedChoice
        labelledBy="settings-speed"
        speed={player.speed}
        onPick={(speed) => {
          onChange({ speed })
        }}
      />
    </SettingRow>
    <SettingRow
      labelId="settings-real"
      hintId="settings-real-hint"
      label="Real time"
      hint="Play waits as long as each step really took."
    >
      <SettingSwitch
        on={player.real}
        name="real-time"
        labelId="settings-real"
        hintId="settings-real-hint"
        onChange={(real) => {
          onChange({ real })
        }}
      />
    </SettingRow>
  </SettingsSection>
)
