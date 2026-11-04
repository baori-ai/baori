import { z } from 'zod'

import { type AgentFlow, CodeStep } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../tools/FindOrder.js'

class Check extends CodeStep {
  override readonly key = 'check'
  override readonly output = z.object({
    clean: z.boolean().describe('it looks clean'),
    blank: z.boolean().describe(' '),
    ok: z.boolean(),
    note: z.string().describe('a note'),
    total: z.number(),
  })
}

class Flag extends CodeStep {
  override readonly key = 'flag'
  override readonly output = z.object({ flag: z.boolean() })
}

export class DescribedGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => c.check.clean)
  }
}

export class PlainBooleanGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => c.check.ok)
  }
}

export class BlankDescribedGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => c.check.blank)
  }
}

export class DescribedStringGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => c.check.note)
  }
}

export class NegatedDescribedGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => !c.check.clean)
  }
}

export class NegatedStringGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => !c.check.note)
  }
}

export class DescribedPartGate extends Base {
  override flow(): AgentFlow {
    return this.step(Check).stopUnless((c) => c.check.clean && c.check.ok)
  }
}

export class TitledGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .stopUnless((c) => c.order.total > 1)
      .orHandOver('fraud-team')
      .title('Keep it small')
  }
}

export class HandOverGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .stopUnless((c) => c.order.total > 1)
      .orHandOver('fraud-team')
  }
}

export class LabelledHandOverGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .stopUnless('it is large', (c) => c.order.total > 1)
      .orHandOver('fraud-team')
  }
}

export class OrStopGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .stopUnless((c) => c.order.total > 1)
      .orStop('too small')
  }
}

export class PlainGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).stopUnless((c) => c.order.total > 1)
  }
}

export class UnreadableGate extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).stopUnless((c) => c.order.total + 1 > 2)
  }
}

export class OneSegmentGate extends Base {
  override flow(): AgentFlow {
    return this.step(Flag)
      .stopUnless((c) => c.flag)
      .step(FindOrder)
  }
}

export class NegatedOneSegmentGate extends Base {
  override flow(): AgentFlow {
    return this.step(Flag)
      .stopUnless((c) => !c.flag)
      .step(FindOrder)
  }
}
