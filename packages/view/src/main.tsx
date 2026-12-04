import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { announceStepUp } from './components/stepup/step-up-confirm.js'
import { Console } from './components/shell/Console.js'
import { ViewAlone } from './components/shell/ViewAlone.js'
import { reportRootError } from './data/root-errors.js'
import { tellFromPage } from './data/story-fetch.js'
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
import './styles/pages.css'
import './styles/needs.css'
import './styles/runs.css'
import './styles/controls.css'
import './styles/learned.css'
import './styles/policies.css'
import './styles/source.css'

const story = tellFromPage(document)
if (story !== undefined) {
  document.title = `${story.plan.title ?? story.agent}: the story of one run`
}

/** PANE_PATH is the console pane page the guard serves with the pane headers; it shows the view itself and never frames `/`. */
const PANE_PATH = '/console/pane'

/** The console's sidebar shows only on the standalone page: never in a frame, on the pane page or in a story file. */
const standalone =
  story === undefined &&
  globalThis.top === globalThis.self &&
  globalThis.location.pathname !== PANE_PATH

/** surface is the console with its sidebar on the standalone page, else the view alone. */
const surface = standalone ? <Console /> : <ViewAlone />

const root = document.getElementById('root')
if (root !== null && !announceStepUp()) {
  createRoot(root, {
    onUncaughtError: reportRootError,
    onCaughtError: reportRootError,
  }).render(<StrictMode>{surface}</StrictMode>)
}
