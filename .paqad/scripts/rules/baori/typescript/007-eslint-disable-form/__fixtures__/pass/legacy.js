export function load(path) {
  /* eslint-disable-next-line no-console -- the loader prints its own banner */
  console.log(`loading ${path}`)
  return path
}

export const pattern = '// eslint-disable'
