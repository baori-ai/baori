import type { ReactElement } from 'react'

import type { NotebookLine } from '../../../state/notebook/reduce-memory.js'
import { UntrustedMark } from '../UntrustedMark.js'

/** The fields of one notebook line, each with its data class and an untrusted mark. */
export const NotebookFields = ({ line }: { readonly line: NotebookLine }): ReactElement | null =>
  line.fields.length === 0 ? null : (
    <ul className="notebook-fields">
      {line.fields.map((name) => {
        const dataClass = line.dataClasses[name]
        return (
          <li key={name} className={`notebook-field chip chip-${dataClass ?? 'plain'}`}>
            {name}
            {dataClass === undefined ? null : <span className="notebook-class">{dataClass}</span>}
            {line.untrusted.includes(name) ? <UntrustedMark where="notebook" /> : null}
          </li>
        )
      })}
    </ul>
  )
