import { useRef } from 'react'

export const Box = () => {
  const box = useRef<HTMLDivElement>()
  return <div ref={box}>box</div>
}
