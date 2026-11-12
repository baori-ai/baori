export const loadDagre = async (): Promise<unknown> => {
  const mod = await import('@dagrejs/dagre')
  return mod
}

export const label = 'lazy'
