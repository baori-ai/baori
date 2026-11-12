import { useReducer, type Reducer } from 'react'

const flip: Reducer<boolean, void> = (on) => !on

export const useFlag = () => useReducer<Reducer<boolean, void>>(flip, false)

export const name = 'flag'
