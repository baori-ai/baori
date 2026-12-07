import type { ReactElement, ReactNode } from 'react'

import type { Frame } from '../../diagram/stage/frame.js'

export interface CameraViewProps {
  readonly frame: Frame
  readonly children: ReactNode
}

/** The camera's frame; inside it the close-up, which Bao's frame loop moves in gently for a big quirk. */
export const CameraView = ({ frame, children }: CameraViewProps): ReactElement => {
  const { x, y, scale } = frame
  const transform = `translate(${String(x)}px, ${String(y)}px) scale(${String(scale)})`
  return (
    <div className="camera" data-scale={scale} style={{ transform }}>
      <div className="close-up" data-close-up="yes">
        {children}
      </div>
    </div>
  )
}
