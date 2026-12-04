import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from './components/App.js'
import { announceStepUp } from './components/stepup/step-up-confirm.js'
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

const story = tellFromPage(document)
if (story !== undefined) {
  document.title = `${story.plan.title ?? story.agent}: the story of one run`
}

/** The pane page shows the console app itself: the guard already sends the pane headers on it, so it never frames `/`. */
const surface = <App />

const root = document.getElementById('root')
if (root !== null && !announceStepUp()) {
  createRoot(root, {
    onUncaughtError: reportRootError,
    onCaughtError: reportRootError,
  }).render(<StrictMode>{surface}</StrictMode>)
}
