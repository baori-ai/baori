import * as React from 'react'

// useRef() in a comment is fine
export function useLatest<T>(value: T): React.RefObject<T> {
  const held = React.useRef(value)
  held.current = value
  return held
}
