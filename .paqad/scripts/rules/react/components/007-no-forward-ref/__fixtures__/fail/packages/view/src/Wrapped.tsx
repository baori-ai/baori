import * as React from 'react'

export const Wrapped = React.forwardRef<HTMLDivElement>((props, ref) => {
  return <div ref={ref} {...props} />
})
