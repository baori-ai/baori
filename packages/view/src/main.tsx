import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from './components/App.js'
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
import './styles/notebook.css'

const story = tellFromPage(document)
if (story !== undefined) {
  document.title = `${story.plan.title ?? story.agent}: the story of one run`
}

const root = document.getElementById('root')
if (root !== null) {
  createRoot(root, {
    onUncaughtError: reportRootError,
    onCaughtError: reportRootError,
  }).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}
