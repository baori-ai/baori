import { evalCodes } from './evals.js'
import { makeCodes } from './make.js'

/** The catalog entries of the make commands and of the eval cases. */
export const madeCodes: readonly [...typeof makeCodes, ...typeof evalCodes] = [
  ...makeCodes,
  ...evalCodes,
]
