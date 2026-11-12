import { useEffect } from 'react'

export function useScroll(target: HTMLElement, top: number): void {
  useEffect(() => {
    target.scrollTop = top
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
}
