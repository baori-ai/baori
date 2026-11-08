import type { ReactElement } from 'react'

import type { SaveStory as Saving } from '../../hooks/story/use-save-story.js'

/** Downloads this run as one story file that plays offline with a double-click. */
export const SaveStory = ({ save }: { readonly save: Saving }): ReactElement => (
  <button type="button" className="player-word" disabled={save.saving} onClick={save.save}>
    {save.saving ? 'Saving the story…' : 'Save the story'}
  </button>
)
