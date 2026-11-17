export const sum = (values: readonly number[]): number =>
  values.reduce((total, value) => total + value, 0)

export const twice = (value: number): number => value * 2

export const same = (value: string): string => value
