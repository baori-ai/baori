import assert from 'node:assert/strict'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ESLint } from 'eslint'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

// A component whose effect reads a prop it does not list: the exhaustive-deps finding.
const violation = `import { useEffect, type ReactElement } from 'react'

export const Probe = ({ count }: { readonly count: number }): ReactElement => {
  useEffect(() => {
    document.title = String(count)
  }, [])
  return <p>{count}</p>
}
`

void test('AC-24: a react-hooks finding in packages/view is a lint error, so npm run lint fails on it', async () => {
  const eslint = new ESLint({ cwd: root })
  const filePath = join(root, 'packages/view/src/components/EmptyState.tsx')
  const [result] = await eslint.lintText(violation, { filePath })
  const hooks = (result?.messages ?? []).filter(
    ({ ruleId }) => ruleId?.startsWith('react-hooks/') === true,
  )
  assert.deepEqual(
    hooks.map(({ ruleId, severity }) => [ruleId, severity]),
    [['react-hooks/exhaustive-deps', 2]],
  )
  assert.ok((result?.errorCount ?? 0) > 0)
})
