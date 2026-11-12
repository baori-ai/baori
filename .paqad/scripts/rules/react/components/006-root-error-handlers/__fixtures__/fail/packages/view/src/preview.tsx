import { createRoot } from 'react-dom/client'

const report = (error: unknown): void => console.error(error)

const root = document.getElementById('preview')
if (root !== null) {
  createRoot(root, { onCaughtError: report }).render(<p>preview</p>)
}
