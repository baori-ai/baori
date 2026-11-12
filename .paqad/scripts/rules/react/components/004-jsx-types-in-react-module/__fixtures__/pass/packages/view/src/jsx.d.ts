import 'react'

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'baori-dot': { size?: number }
    }
  }
}
