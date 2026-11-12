declare module 'react-dom' {
  export const version: string
}

declare namespace JSX {
  interface IntrinsicElements {
    'baori-ring': { radius?: number }
  }
}
