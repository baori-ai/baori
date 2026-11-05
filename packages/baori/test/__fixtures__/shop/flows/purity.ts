import { spawnSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { connect } from 'node:net'

import type { AgentFlow } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../app/tools/FindOrder.js'

export class Throws extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      throw new RangeError('the secret 42')
    })
  }
}

export class Clock extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => ({ orderId: String(Date.now()) }))
  }
}

export class Writes extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      writeFileSync('written.txt', 'x')
      return { orderId: 'x' }
    })
  }
}

export class Reads extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => ({ orderId: readFileSync('/etc/hosts', 'utf8') }))
  }
}

export class Spawns extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => ({ orderId: String(spawnSync('ls').status) }))
  }
}

export class Dials extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      connect(9, '127.0.0.1')
      return { orderId: 'x' }
    })
  }
}

export class Spins extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with((c) => {
      for (;;) if (c.input.orderId === 'never') break
      return { orderId: 'x' }
    })
  }
}

export class Peeks extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      const text = readFileSync(new URL('../app/agents/shop/agent.yaml', import.meta.url), 'utf8')
      return { [text]: 1 }
    })
  }
}

export const notAgent = { name: 'not an agent' }
