interface DagreLike {
  readonly width: number
}

const shape = {} as unknown as DagreLike

export const width = (): number => shape.width
