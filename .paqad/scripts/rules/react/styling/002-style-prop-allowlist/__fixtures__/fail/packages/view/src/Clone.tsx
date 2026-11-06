import { cloneElement, type ReactElement } from 'react'
export const A = (e: ReactElement) => cloneElement(e, { style: { color: 'red' } })
