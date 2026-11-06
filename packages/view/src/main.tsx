import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from './components/App.js'
import './tokens.css'

const root = document.getElementById('root')
if (root !== null) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}
