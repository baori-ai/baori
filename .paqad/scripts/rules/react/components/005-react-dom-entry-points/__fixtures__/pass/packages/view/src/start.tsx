import { createRoot } from 'react-dom/client'
import { renderToString } from 'react-dom/server'

export const start = (element: HTMLElement): void => {
  createRoot(element).render(<p>hello</p>)
}

export const html = (): string => renderToString(<p>hello</p>)
