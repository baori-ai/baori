import { useEffect } from 'react'

export const Banner = ({ text }: { text: string }) => {
  useEffect(() => {
    document.title = text
  })
  return <p>{text}</p>
}
