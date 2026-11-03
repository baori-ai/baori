export interface Row {
  key: string
  value: string
}

export const keyOf = (row: Row): string => row.key
