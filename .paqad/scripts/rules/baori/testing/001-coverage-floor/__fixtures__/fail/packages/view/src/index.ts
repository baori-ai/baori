export interface Box {
  label: string
  dashed: boolean
}

export const draw = (box: Box): string => (box.dashed ? `[${box.label}]` : box.label)
