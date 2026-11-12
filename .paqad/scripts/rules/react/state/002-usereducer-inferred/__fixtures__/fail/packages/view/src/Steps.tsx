import * as React from 'react'

const next = (step: number, by: number): number => step + by

export const Steps = () => {
  const [step, move] = React.useReducer<number, [number]>(next, 0)
  return <button type="button" onClick={() => move(1)}>{step}</button>
}
