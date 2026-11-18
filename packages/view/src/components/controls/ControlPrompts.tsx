import type { ReactElement } from 'react'

import type { Buttons, ControlPartProps, Opener } from './ControlButtons.js'
import { ControlConfirm } from './ControlConfirm.js'
import { ReleaseScreen } from './ReleaseScreen.js'

/** Gives the focus back to the button that opened a prompt, or the first control button when it went. */
const giveBack = (buttons: Buttons, opener: Opener): void => {
  setTimeout(() => {
    ;(buttons.get(opener) ?? [...buttons.values()][0])?.focus()
  })
}

/** The prompt open now: the confirmation of a move, or the release screen of the held runs. */
export const ControlPrompts = ({ model, buttons }: ControlPartProps): ReactElement | null => {
  const { confirming, read } = model
  if (confirming !== undefined) {
    return (
      <ControlConfirm
        move={confirming}
        onConfirm={(reason) => {
          giveBack(buttons, confirming)
          model.confirm(reason)
        }}
        onCancel={() => {
          giveBack(buttons, confirming)
          model.cancel()
        }}
      />
    )
  }
  if (!model.releasing || read?.heldRuns === undefined) return null
  return (
    <ReleaseScreen
      runs={read.heldRuns}
      busy={model.busy !== undefined}
      onAct={model.held}
      onClose={() => {
        giveBack(buttons, 'release')
        model.openRelease(false)
      }}
    />
  )
}
