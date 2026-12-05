import type { ReactElement } from 'react'

import type { LookModel } from '../../hooks/shell/use-look.js'
import { useSettingPicks } from '../../hooks/shell/use-setting-picks.js'
import { MotionSection } from './MotionSection.js'
import { NotKept } from './NotKept.js'
import { PlaybackSection } from './PlaybackSection.js'
import { SettingsSection } from './SettingsSection.js'
import { ThemeCards } from './ThemeCards.js'
import { WordsSection } from './WordsSection.js'

export interface SettingsPageProps {
  readonly look: LookModel
}

/**
 * Settings: how the console looks and moves for this person, kept in this browser only. Speed, Real time and Words
 * are the same preferences the player bar and the header's Technical switch keep, so each side shows the other's
 * change.
 */
export const SettingsPage = ({ look }: SettingsPageProps): ReactElement => {
  const picks = useSettingPicks(look)
  return (
    <main className="settings" data-page="settings">
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="settings">
          Settings
        </h1>
        <p className="lede">
          How the console looks and moves for you. These are kept in this browser only.
        </p>
      </header>
      {picks.lost ? <NotKept /> : null}
      <div className="settings-box">
        <SettingsSection
          titleId="settings-appearance"
          title="Appearance"
          sentence="System follows your computer. The same switch is in the sidebar."
        >
          <ThemeCards labelledBy="settings-appearance" value={look.theme} onPick={picks.theme} />
        </SettingsSection>
        <MotionSection
          motion={look.motion}
          onPick={picks.motion}
          personality={picks.personality}
          onPersonality={picks.bao}
        />
        <PlaybackSection player={picks.player} onChange={picks.playback} />
        <WordsSection technical={picks.technical} onPick={picks.words} />
      </div>
    </main>
  )
}
