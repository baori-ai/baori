export const durationMs = (text: string): number => {
  const value = text.trim()
  const amount = Number.parseFloat(value)
  return value.endsWith('s') && !value.endsWith('ms') ? amount * 1000 : amount
}

export const unit = 'ms'
