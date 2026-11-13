import { duration, type Unit } from './durations.js'
import { FlowCore } from './FlowCore.js'

/** The time verbs of decision 43.6: durations read like sentences, never strings. */
export class TimeVerbs<C, W> extends FlowCore<C> {
  /** A pause as its own line. */
  wait(amount: number, unit: Unit): W {
    return this.addLine({ kind: 'wait', pause: { for: duration(amount, unit) } }).retype<W>()
  }

  /** A pause until a moment. */
  waitUntil(moment: Date): W {
    return this.addLine({ kind: 'wait', pause: { until: moment.toISOString() } }).retype<W>()
  }

  waitMinutes(amount: number): W {
    return this.wait(amount, 'minutes')
  }

  waitHours(amount: number): W {
    return this.wait(amount, 'hours')
  }

  waitDays(amount: number): W {
    return this.wait(amount, 'days')
  }

  waitWeeks(amount: number): W {
    return this.wait(amount, 'weeks')
  }

  waitAMinute(): W {
    return this.wait(1, 'minutes')
  }

  waitAnHour(): W {
    return this.wait(1, 'hours')
  }

  waitADay(): W {
    return this.wait(1, 'days')
  }

  waitAWeek(): W {
    return this.wait(1, 'weeks')
  }

  withinMinutes(amount: number): this {
    return this.within(amount, 'minutes')
  }

  withinHours(amount: number): this {
    return this.within(amount, 'hours')
  }

  withinDays(amount: number): this {
    return this.within(amount, 'days')
  }

  withinWeeks(amount: number): this {
    return this.within(amount, 'weeks')
  }

  withinAMinute(): this {
    return this.within(1, 'minutes')
  }

  withinAnHour(): this {
    return this.within(1, 'hours')
  }

  withinADay(): this {
    return this.within(1, 'days')
  }

  withinAWeek(): this {
    return this.within(1, 'weeks')
  }

  afterMinutes(amount: number): this {
    return this.after(amount, 'minutes')
  }

  afterHours(amount: number): this {
    return this.after(amount, 'hours')
  }

  afterDays(amount: number): this {
    return this.after(amount, 'days')
  }

  afterWeeks(amount: number): this {
    return this.after(amount, 'weeks')
  }

  afterAMinute(): this {
    return this.after(1, 'minutes')
  }

  afterAnHour(): this {
    return this.after(1, 'hours')
  }

  afterADay(): this {
    return this.after(1, 'days')
  }

  afterAWeek(): this {
    return this.after(1, 'weeks')
  }

  remindAfterMinutes(amount: number): this {
    return this.remindAfter(amount, 'minutes')
  }

  remindAfterHours(amount: number): this {
    return this.remindAfter(amount, 'hours')
  }

  remindAfterDays(amount: number): this {
    return this.remindAfter(amount, 'days')
  }

  remindAfterWeeks(amount: number): this {
    return this.remindAfter(amount, 'weeks')
  }

  remindAfterAMinute(): this {
    return this.remindAfter(1, 'minutes')
  }

  remindAfterAnHour(): this {
    return this.remindAfter(1, 'hours')
  }

  remindAfterADay(): this {
    return this.remindAfter(1, 'days')
  }

  remindAfterAWeek(): this {
    return this.remindAfter(1, 'weeks')
  }

  escalateAfterMinutes(amount: number): this {
    return this.escalateAfter(amount, 'minutes')
  }

  escalateAfterHours(amount: number): this {
    return this.escalateAfter(amount, 'hours')
  }

  escalateAfterDays(amount: number): this {
    return this.escalateAfter(amount, 'days')
  }

  escalateAfterWeeks(amount: number): this {
    return this.escalateAfter(amount, 'weeks')
  }

  escalateAfterAMinute(): this {
    return this.escalateAfter(1, 'minutes')
  }

  escalateAfterAnHour(): this {
    return this.escalateAfter(1, 'hours')
  }

  escalateAfterADay(): this {
    return this.escalateAfter(1, 'days')
  }

  escalateAfterAWeek(): this {
    return this.escalateAfter(1, 'weeks')
  }
}
