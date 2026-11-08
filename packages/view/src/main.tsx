import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from './components/App.js'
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

const root = document.getElementById('root')
if (root !== null) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}
