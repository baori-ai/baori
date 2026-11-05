import { type AgentFlow, HandOver, step } from '../../../../src/index.js'
import { Base } from '../base.js'
import { Assist } from '../helper.js'
import { Guess, Lead, Loud, Paid, Shown, SortTicket, Tally, WriteNote } from '../parts.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'
import { PayBack } from '../app/tools/PayBack.js'
import { PayLater } from '../app/tools/PayLater.js'

export class Happy extends Base {
  override flow(): AgentFlow {
    return this.step(SortTicket)
      .stopUnless('it is a refund', (c) => c.kind === 'refund')
      .parallel('lookups', [step(FindOrder), step(FindPerson).optional()])
      .step(Assist)
      .orHandOver('helpers')
      .approval(Shown)
      .when((c) => c.order.total >= 50)
      .withinHours(4)
      .remindAfterHours(1)
      .escalateAfterADay()
      .approval(Lead)
      .when('the lead wants it', (c) => c.order.total < 10)
      .orHandOver('finance')
      .waitAnHour()
      .step(PayBack)
      .with((c) => ({ orderId: c.order.id, amount: c.shown.amount }))
      .tries(5)
      .orUse(PayLater)
      .step(Tally)
      .with((c) => ({ sum: c.payment.amount }))
      .afterMinutes(5)
      .orContinue()
      .step(WriteNote)
      .orUse(HandOver.to('writers'))
      .notify(Paid)
      .when((c) => c.payment.ok)
      .output((c) => ({ total: c.helped.total }))
      .onFailed()
      .handOver('support')
  }
}

export class Minimal extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}

export class Stops extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .stopUnless((c) => c.order.total)
      .orStop('nothing to pay')
      .stopUnless((c) => c.order.id !== 'x')
      .onFailed()
      .stop('broken')
  }
}

export class Alerts extends Base {
  override flow(): AgentFlow {
    return this.parallel('both', [step(FindOrder)])
      .onFailed()
      .alert('ops@example.com')
  }
}

export class Defaults extends Base {
  override flow(): AgentFlow {
    return this.step(Guess).step(FindOrder).notify(Loud)
  }
}
