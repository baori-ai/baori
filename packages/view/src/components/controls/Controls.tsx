import { useState, type ReactElement } from 'react'

import type { ControlsApi } from '../../data/controls-api.js'
import { useControls, type ControlsModel } from '../../hooks/use-controls.js'
import {
  bannerOf,
  moveName,
  movesFrom,
  offersRelease,
  type Move,
} from '../../state/controls/controls.js'
import { Notice } from '../Notice.js'
import { ControlConfirm } from './ControlConfirm.js'
import { ReleaseScreen } from './ReleaseScreen.js'

export interface ControlsProps {
  readonly api: ControlsApi
}

type Opener = Move | 'release'

type Buttons = Map<Opener, HTMLButtonElement>

interface PartProps {
  readonly model: ControlsModel
  readonly buttons: Buttons
}

/** Gives the focus back to the button that opened a prompt, or the first control button when it went. */
const giveBack = (buttons: Buttons, opener: Opener): void => {
  setTimeout(() => {
    ;(buttons.get(opener) ?? [...buttons.values()][0])?.focus()
  })
}

const keep = (buttons: Buttons, opener: Opener) => (node: HTMLButtonElement | null) => {
  if (node === null) buttons.delete(opener)
  else buttons.set(opener, node)
}

const ControlButtons = ({ model, buttons }: PartProps): ReactElement => (
  <div className="control-buttons" data-control-buttons="yes">
    {movesFrom(model.read?.state.action).map((move) => (
      <button
        key={move}
        type="button"
        className={move === 'emergencyStop' ? 'quiet control-danger' : 'quiet'}
        data-control={move}
        disabled={model.busy !== undefined}
        ref={keep(buttons, move)}
        onClick={() => {
          model.press(move)
        }}
      >
        {model.busy === move ? 'Applying' : moveName(move)}
      </button>
    ))}
    {offersRelease(model.read) ? (
      <button
        type="button"
        className="quiet"
        data-control="release"
        disabled={model.busy !== undefined}
        ref={keep(buttons, 'release')}
        onClick={() => {
          model.openRelease(true)
        }}
      >
        Held runs
      </button>
    ) : null}
  </div>
)

const Prompts = ({ model, buttons }: PartProps): ReactElement | null => {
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

/** The control banner in the notices strip, the moves allowed now, their confirmation and the release screen. */
export const Controls = ({ api }: ControlsProps): ReactElement => {
  const model = useControls(api)
  const [buttons] = useState<Buttons>(() => new Map())
  const banner = bannerOf(model.read)
  return (
    <div className="controls" data-controls={model.read?.state.action ?? 'unknown'}>
      {banner.lines.map((line) => (
        <Notice key={line} tone={banner.tone} text={line} />
      ))}
      <ControlButtons model={model} buttons={buttons} />
      {model.refusal === undefined ? null : (
        <p className="said control-refusal" role="alert" data-control-refusal="yes">
          {model.refusal}
        </p>
      )}
      <Prompts model={model} buttons={buttons} />
    </div>
  )
}
