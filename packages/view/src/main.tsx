import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { announceStepUp } from './components/stepup/step-up-confirm.js'
import { Pane } from './components/panel/Pane.js'
import { Console } from './components/shell/Console.js'
import { ViewAlone } from './components/shell/ViewAlone.js'
import { reportRootError } from './data/root-errors.js'
import { tellFromPage } from './data/story-fetch.js'
import { PANE_PATH } from './state/pane/bridge.js'
import './tokens.css'
import './styles/base.css'
import './styles/diagram.css'
import './styles/journey.css'
import './styles/dot.css'
import './styles/approval-stage.css'
import './styles/ending.css'
import './styles/frames.css'
import './styles/player.css'
import './styles/shell.css'
import './styles/panel.css'
import './components/learning/learning.css'
import './components/brain/brain.css'
import './styles/notebook.css'
import './styles/console.css'
import './styles/settings.css'

const story = tellFromPage(document)
if (story !== undefined) {
  document.title = `${story.plan.title ?? story.agent}: the story of one run`
}

/** paneOrigin is Egret's product origin the pane page carries, so the frame reads messages from that one origin. */
const paneOrigin = document.querySelector('meta[name="pane-origin"]')?.getAttribute('content') ?? ''

/** The console's sidebar shows only on the standalone page: never in a frame, on the pane page or in a story file. */
const standalone = story === undefined && globalThis.top === globalThis.self

/** surface is the framed console pane when the guard served the pane page, else the console or the view alone. */
const surface =
  globalThis.location.pathname === PANE_PATH ? (
    <Pane src="/" fullPage="/console/sign-in/start" origin={paneOrigin} />
  ) : standalone ? (
    <Console />
  ) : (
    <ViewAlone />
  )

const root = document.getElementById('root')
if (root !== null && !announceStepUp()) {
  createRoot(root, {
    onUncaughtError: reportRootError,
    onCaughtError: reportRootError,
  }).render(<StrictMode>{surface}</StrictMode>)
}
