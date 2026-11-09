import { Tool } from 'baori'

/** Loads the fake at run time. */
export class Lazy extends Tool {
  async run() {
    const { shop } = await import('../fakes/shop.js')
    return shop
  }
}
