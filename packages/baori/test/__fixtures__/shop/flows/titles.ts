import { type AgentFlow, step } from '../../../../src/index.js'
import { Base } from '../base.js'
import { Lead, Paid, Shown } from '../parts.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'
import { PayBack } from '../app/tools/PayBack.js'
import { PayLater } from '../app/tools/PayLater.js'

export class TitleGiven extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when('the lead wants it', (c) => c.order.total > 5)
      .title('Ask the lead')
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class LabelGiven extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when('the lead wants it', (c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class WordsDerived extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when((c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class NoCondition extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class Compound extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when((c) => c.order.total > 1 && c.order.id)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class NoWords extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when(() => true)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class NoWordsLabelled extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when('always', () => true)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class EmptyLabel extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when('', (c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class TwoWaits extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).waitMinutes(10).waitHours(2)
  }
}

export class RefusedCondition extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lead)
      .when(() => {
        throw new RangeError('the secret 42')
      })
  }
}

export class Defaults extends Base {
  override flow(): AgentFlow {
    return this.parallel('lookups', [step(FindOrder), step(FindPerson).optional()])
      .waitMinutes(10)
      .approval(Shown)
      .step(PayBack)
      .with((c) => ({ orderId: c.order.id, amount: c.shown.amount }))
      .notify(Paid)
  }
}

export class GroupWords extends Base {
  override flow(): AgentFlow {
    return this.parallel('lookBoth', [step(FindOrder)])
  }
}

export class GroupTitled extends Base {
  override flow(): AgentFlow {
    return this.parallel('lookups', [step(FindOrder)]).title('Look up the order')
  }
}
