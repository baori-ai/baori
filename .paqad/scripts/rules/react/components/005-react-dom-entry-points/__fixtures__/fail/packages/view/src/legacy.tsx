import ReactDOM from 'react-dom'

export const mount = (element: HTMLElement): void => {
  ReactDOM.render(<p>hello</p>, element)
}

export const name = 'legacy'
