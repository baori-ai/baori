import type { NotebookLine, ShelfSearch, ShelfSync } from './reduce-memory.js'
import { daysAgoWords, keptForWords } from '../story/words.js'

/**
 * What a notebook line says it did. A remember in a fakes, replay or test run wrote nothing to a
 * real store, so it says would remember and never when the record was last written.
 */
export const verbWords = (line: NotebookLine, rehearsal: boolean): string => {
  if (line.verb === 'forget') return 'forgot'
  if (line.verb === 'recall') return line.defaults ? 'recalled, nothing remembered yet' : 'recalled'
  if (line.marker) return 'did not remember: this subject is not to be remembered'
  return line.wouldRemember || rehearsal ? 'would remember' : 'remembered'
}

/** Whether a line in a live run read or wrote a stored record, so the date the guard sent is told. */
const touchedRecord = (line: NotebookLine, rehearsal: boolean): boolean =>
  !rehearsal &&
  ((line.verb === 'remember' && !line.wouldRemember) || (line.verb === 'recall' && !line.defaults))

/** The quiet line under a notebook line: the store, how long it keeps a record, when it was written. */
export const notebookMeta = (
  line: NotebookLine,
  rehearsal: boolean,
  now: number | undefined,
): string => {
  const live = touchedRecord(line, rehearsal)
  const written =
    live && line.lastWritten !== undefined && now !== undefined
      ? [`remembered ${daysAgoWords(line.lastWritten, now)}`]
      : []
  return [
    ...(line.store === undefined ? [] : [`in ${line.store}`]),
    keptForWords(line.keepDays),
    ...(line.subjectKind === undefined ? [] : [`about a ${line.subjectKind.replace(/-/g, ' ')}`]),
    ...written,
  ].join(' · ')
}

/** What a search on the bookshelf says: the set and how it was searched. */
export const searchWords = (search: ShelfSearch): string =>
  `searched ${search.set} by ${search.search === 'meaning' ? 'meaning' : 'words'}` +
  (search.subjectKind === undefined ? '' : `, for one ${search.subjectKind.replace(/-/g, ' ')}`)

/** What reading a set in gave, in counts. */
export const syncWords = ({ set, documents, passages, removed }: ShelfSync): string =>
  `read ${set} in: ${String(documents)} documents, ${String(passages)} passages` +
  (removed === 0 ? '' : `, ${String(removed)} removed`)
