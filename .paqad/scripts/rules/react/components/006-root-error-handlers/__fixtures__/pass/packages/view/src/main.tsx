import { createRoot } from 'react-dom/client'

const report = (error: unknown): void => console.error(error)

const root = document.getElementById('root')
if (root !== null) {
  createRoot(root, { onUncaughtError: report, onCaughtError: report }).render(<p>hi</p>)
}
