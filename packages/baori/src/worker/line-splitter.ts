/** Cuts text arriving in chunks into whole lines. */
export interface LineSplitter {
  readonly push: (chunk: string) => void
  readonly end: () => void
}

/** A line split across two chunks comes out once, and a last line with no newline comes out at the end. */
export function splitLines(emit: (line: string) => void): LineSplitter {
  let held = ''
  return {
    push: (chunk) => {
      const parts = (held + chunk).split('\n')
      held = parts.pop() ?? ''
      for (const part of parts) emit(part.replace(/\r$/, ''))
    },
    end: () => {
      if (held !== '') emit(held.replace(/\r$/, ''))
      held = ''
    },
  }
}
