import { useEffect, useRef, type ReactElement } from 'react'

export interface CardHeadProps {
  readonly takeFocus: boolean
  readonly condition?: string | undefined
}

export const CardHead = ({ takeFocus, condition }: CardHeadProps): ReactElement => {
  const head = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (takeFocus) head.current?.focus()
  }, [takeFocus])
  return (
    <>
      <h2 className="card-title" ref={head} tabIndex={-1}>
        This run is holding for you
      </h2>
      {condition === undefined ? null : <p className="card-condition">{condition}</p>}
    </>
  )
}
