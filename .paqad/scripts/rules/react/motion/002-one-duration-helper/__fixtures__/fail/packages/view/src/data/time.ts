export const toMs = (text: string): number => {
  const value = text.trim()
  if (value.endsWith('ms')) return Number(value.slice(0, -2))
  return Number(value.replace(/s$/, '')) * 1000
}

export const label = 'time'
