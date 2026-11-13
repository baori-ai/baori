import type { ReactElement } from 'react'

import { notebookMeta, verbWords } from '../../../state/notebook/notebook-words.js'
import type { NotebookLine } from '../../../state/notebook/reduce-memory.js'
import { NotebookFields } from './NotebookFields.js'

export interface NotebookProps {
  readonly lines: readonly NotebookLine[]
  readonly rehearsal: boolean
  readonly now: number | undefined
}

const ARROWS = { recall: '←', remember: '→', forget: '×' } as const

/** The notebook beside the flow: a line out on recall, a line in on remember, never a subject id. */
export const Notebook = ({ lines, rehearsal, now }: NotebookProps): ReactElement => (
  <section className="shelf notebook" aria-label="Notebook">
    <h2 className="shelf-title">Notebook</h2>
    <ol className="shelf-lines">
      {lines.map((line, index) => (
        <li
          key={`${line.path}-${String(index)}`}
          className={`shelf-line is-${line.verb}`}
          data-step={line.path}
        >
          <p className="shelf-head">
            <span className="shelf-arrow" aria-hidden="true">
              {ARROWS[line.verb]}
            </span>
            <span className="shelf-name">{line.memory}</span>
            <span className="shelf-verb">{verbWords(line, rehearsal)}</span>
          </p>
          <NotebookFields line={line} />
          <p className="shelf-meta">{notebookMeta(line, rehearsal, now)}</p>
        </li>
      ))}
    </ol>
  </section>
)
