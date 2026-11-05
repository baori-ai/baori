import type { AgentFlow } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../app/tools/FindOrder.js'

const at = new Date(Date.UTC(2026, 0, 2))

export class Waits extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .waitMinutes(10)
      .as('w1')
      .waitHours(2)
      .as('w2')
      .waitDays(3)
      .as('w3')
      .waitWeeks(4)
      .as('w4')
      .waitAMinute()
      .as('w5')
      .waitAnHour()
      .as('w6')
      .waitADay()
      .as('w7')
      .waitAWeek()
      .as('w8')
      .wait(5, 'minutes')
      .as('w9')
      .waitUntil(at)
      .as('w10')
      .title('Wait for the new year')
  }
}
