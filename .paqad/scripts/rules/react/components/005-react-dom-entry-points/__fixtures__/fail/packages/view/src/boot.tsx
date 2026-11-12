import { createRoot } from 'react-dom'
import { renderToString } from 'react-dom/client'

export const boot = (element: HTMLElement): string => {
  createRoot(element).render(<p>hello</p>)
  return renderToString(<p>hello</p>)
}
