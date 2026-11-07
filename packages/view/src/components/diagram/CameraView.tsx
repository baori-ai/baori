import type { ReactElement, ReactNode } from 'react'

import type { Frame } from '../../diagram/stage/frame.js'

export interface CameraViewProps {
  readonly frame: Frame
  readonly children: ReactNode
}

export const CameraView = ({ frame, children }: CameraViewProps): ReactElement => {
  const { x, y, scale } = frame
  const transform = `translate(${String(x)}px, ${String(y)}px) scale(${String(scale)})`
  return (
    <div className="camera" data-scale={scale} style={{ transform }}>
      {children}
    </div>
  )
}
