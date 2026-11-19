import type { AgentFlow } from '../../../../src/index.js'
import { Base } from '../base.js'
import { CheckIdentity, CheckTooOften, QuickCheck } from '../app/tools/CheckIdentity.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { VerifyIdentity } from '../app/tools/VerifyIdentity.js'
import { Tally } from '../parts.js'

export class SlowDefault extends Base {
  override flow(): AgentFlow {
    return this.step(VerifyIdentity)
      .with((c) => ({ personId: c.input.personId }))
      .output(() => ({ total: 1 }))
  }
}

export class SlowHours extends Base {
  override flow(): AgentFlow {
    return this.step(VerifyIdentity)
      .with((c) => ({ personId: c.input.personId }))
      .withinHours(2)
      .output(() => ({ total: 1 }))
  }
}

export class SlowMinutes extends Base {
  override flow(): AgentFlow {
    return this.step(VerifyIdentity)
      .withinMinutes(30)
      .with((c) => ({ personId: c.input.personId }))
      .output(() => ({ total: 1 }))
  }
}

export class QuickWithin extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .with((c) => ({ orderId: c.input.orderId }))
      .withinHours(1)
  }
}

export class CodeWithin extends Base {
  override flow(): AgentFlow {
    return this.step(Tally).withinMinutes(5)
  }
}

export class Checked extends Base {
  override flow(): AgentFlow {
    return this.step(CheckIdentity)
      .with((c) => ({ personId: c.input.personId }))
      .output(() => ({ total: 1 }))
  }
}

export class CheckedTooOften extends Base {
  override flow(): AgentFlow {
    return this.step(CheckTooOften)
      .with((c) => ({ personId: c.input.personId }))
      .output(() => ({ total: 1 }))
  }
}

export class QuickChecked extends Base {
  override flow(): AgentFlow {
    return this.step(QuickCheck)
      .with((c) => ({ personId: c.input.personId }))
      .output(() => ({ total: 1 }))
  }
}
