import { Tool } from 'baori'

export * from '../fakes/shop.js'

/** Hands every export of the fake on. */
export class StarExport extends Tool {
  run() {
    return 'handed on'
  }
}
