import { createRoot, type RootOptions } from 'react-dom/client'

const options: RootOptions = {
  onUncaughtError: (error) => console.error(error),
  onCaughtError: (error) => console.warn(error),
}

createRoot(document.body, options).render(<p>story</p>)
