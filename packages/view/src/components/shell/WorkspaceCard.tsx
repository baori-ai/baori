import type { ReactElement } from 'react'

import { workspaceLine } from '../../state/shell/workspace-words.js'
import type { ViewState } from '../../state/view-state.js'

export interface WorkspaceCardProps {
  readonly state: Pick<ViewState, 'mode' | 'models'>
}

/** Where this console runs, in the mode line the guard's answer gives: Local · fakes, or the live words. */
export const WorkspaceCard = ({ state }: WorkspaceCardProps): ReactElement => (
  <p className="workspace-card" data-workspace="yes">
    {workspaceLine(state)}
  </p>
)
