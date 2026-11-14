import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '../..')

/** Runs the named tests of one test file under folder, which must all pass and be at least one. */
export function proves(file: string, names: string, folder = 'packages/baori'): () => void {
  return () => {
    const args = ['--import', 'tsx', '--test', '--test-name-pattern', names, `test/${file}`]
    const env = { ...process.env }
    Reflect.deleteProperty(env, 'NODE_TEST_CONTEXT')
    const options = { cwd: join(root, folder), encoding: 'utf8' as const, env }
    const done = spawnSync(process.execPath, args, options)
    assert.equal(done.status, 0, `${file}:\n${done.stdout}${done.stderr}`)
    assert.doesNotMatch(done.stdout, /pass 0\b/u, file)
  }
}
