import type { StreamEvent } from './types.ts'

/**
 * Ordered shows a run's events once each in seq order: an event before the next one due or already held is a
 * duplicate and is dropped, and one that arrives early is held until the gap before it fills.
 */
export class Ordered {
  private next: number
  private readonly held = new Map<number, StreamEvent>()

  constructor(from: number) {
    this.next = Math.max(from, 1)
  }

  /** The seq of the last event shown, 0 before any. */
  get last(): number {
    return this.next - 1
  }

  /** Whether an event is held waiting for an earlier one. */
  get gap(): boolean {
    return this.held.size > 0
  }

  /** Takes an event and gives every event now due, in seq order. */
  push(event: StreamEvent): StreamEvent[] {
    if (event.seq < this.next || this.held.has(event.seq)) {
      return []
    }
    this.held.set(event.seq, event)
    const due: StreamEvent[] = []
    for (
      let found = this.held.get(this.next);
      found !== undefined;
      found = this.held.get(this.next)
    ) {
      this.held.delete(this.next)
      due.push(found)
      this.next += 1
    }
    return due
  }
}
