export interface Options {
  retries: number // how many times to retry
  timeout: number
}

export const defaults: Options = { retries: 3, timeout: 1000 } /* ms */
