import * as React from 'react'

export function useTimer(): React.RefObject<number | undefined> {
  const timer = React.useRef()
  return timer
}
