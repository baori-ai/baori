import { forwardRef } from 'react'
const Inner = () => <div />
export const Wrapped = forwardRef(Inner)
