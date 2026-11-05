import { Tool } from '../../../../../../src/index.js'

const stop = (): never => {
  throw new Error('a tool no agent uses was imported')
}

stop()

export class Unused extends Tool {}
