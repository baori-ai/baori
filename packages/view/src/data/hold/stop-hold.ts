/**
 * Whether the page keeps its calls to the controls alone: an emergency stop left the guard a small capacity, which
 * serves sign-in, the controls and the undo. While it is held every run stream is closed and no list is polled.
 */
export class StopHold {
  private on = false
  private readonly watchers = new Set<() => void>()

  held(): boolean {
    return this.on
  }

  set(held: boolean): void {
    if (held === this.on) return
    this.on = held
    for (const tell of [...this.watchers]) tell()
  }

  /** Tells each change until the answer is called. */
  watch(tell: () => void): () => void {
    this.watchers.add(tell)
    return () => {
      this.watchers.delete(tell)
    }
  }
}

/** The one hold of the page. */
export const stopHold = new StopHold()
