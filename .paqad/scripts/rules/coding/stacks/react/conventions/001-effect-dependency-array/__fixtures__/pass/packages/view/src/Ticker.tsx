import { useEffect, useState } from 'react'

export const Ticker = ({ every }: { every: number }) => {
  const [count, setCount] = useState(0)
  useEffect(() => {
    const id = setInterval(() => setCount((c) => c + 1), every)
    return () => clearInterval(id)
  }, [every])
  return <span>{count}</span>
}
