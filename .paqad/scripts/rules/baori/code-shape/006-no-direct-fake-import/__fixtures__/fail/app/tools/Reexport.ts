import { Tool } from 'baori'

export { shop } from '../fakes/shop.js'

/** Hands the fake on to whoever imports this tool. */
export class Reexport extends Tool {
  run() {
    return 'handed on'
  }
}
