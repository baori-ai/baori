import { useId, type ReactElement } from 'react'

import type { AppModel } from '../../../hooks/use-app.js'
import { UseKeyButton } from '../../key/UseKeyButton.js'

export interface AccessKeyProps {
  readonly keyModel: AppModel['key']
}

/**
 * The access key form: the key is tried on the guard and kept for this tab only, never shown back, never put in the
 * address, localStorage or a log line. The field is uncontrolled, so the form clears it after each submit.
 */
export const AccessKey = ({ keyModel }: AccessKeyProps): ReactElement => {
  const titleId = useId()
  return (
    <section className="page-box" aria-labelledby={titleId} data-access-key="yes">
      <h2 id={titleId}>Access key</h2>
      <form
        className="access-key"
        aria-labelledby={titleId}
        action={async (data) => {
          const key = data.get('key')
          if (typeof key === 'string' && key.trim() !== '') await keyModel.give(key)
        }}
      >
        <label>
          Key for a real guard
          <input type="password" name="key" autoComplete="off" />
        </label>
        <small className="quiet-line">Kept in this browser tab only, never saved.</small>
        {keyModel.asking ? (
          <p role="alert">{keyModel.sentence ?? 'This guard needs a key.'}</p>
        ) : null}
        <UseKeyButton className="action" />
      </form>
    </section>
  )
}
