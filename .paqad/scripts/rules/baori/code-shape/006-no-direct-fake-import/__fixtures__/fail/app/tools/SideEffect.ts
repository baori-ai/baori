import { Tool } from 'baori'
import '../fakes/shop.js'

/** Loads the fake for what loading it does. */
export class SideEffect extends Tool {
  run() {
    return 'loaded'
  }
}
