import { fileURLToPath } from 'node:url'

/** The folder of the baori package, the same whether this runs from src/ or from dist/: three levels up. */
export const packageRoot: string = fileURLToPath(new URL('../../../', import.meta.url))
