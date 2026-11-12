import { useReducer } from 'react'

type Action = { readonly type: 'add' } | { readonly type: 'reset' }

const reduce = (count: number, action: Action): number => (action.type === 'add' ? count + 1 : 0)

export const useCount = () => useReducer(reduce, 0)
