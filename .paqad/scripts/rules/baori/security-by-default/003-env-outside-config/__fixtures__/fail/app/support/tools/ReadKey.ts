import { env, Tool } from 'baori'

/** Reads a key with env() outside config/. */
export class ReadKey extends Tool {
  run() {
    return { token: env('CARRIER_TOKEN') }
  }
}
