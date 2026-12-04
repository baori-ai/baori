// @obligation AC-16
// @obligation AC-20
// The packages whose coverage tsx miscounted run on Node's own TypeScript support, and CI keeps the Go cache warm.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const NATIVE = ['signer', 'mcp', 'brain', 'stream-client', 'create-baori']

void test('AC-16: the five packages test with node --test at the 95% floors and build .ts imports to .js', () => {
  for (const name of NATIVE) {
    const pkg = JSON.parse(read(`packages/${name}/package.json`)) as {
      scripts: Record<string, string>
    }
    const command = pkg.scripts.test ?? ''
    assert.match(command, /^node --test /u, name)
    for (const floor of ['lines', 'branches', 'functions'])
      assert.ok(command.includes(`--test-coverage-${floor}=95`), `${name} ${floor}`)
    const config = JSON.parse(read(`packages/${name}/tsconfig.json`)) as {
      compilerOptions: Record<string, unknown>
    }
    assert.equal(config.compilerOptions.rewriteRelativeImportExtensions, true, name)
  }
})

void test('AC-20: every setup-go restores the Go cache from runtime/go.sum, and CI builds the guard before the suites', () => {
  const workflows = readdirSync(join(root, '.github/workflows')).filter((one) =>
    one.endsWith('.yml'),
  )
  for (const file of workflows) {
    const text = read(`.github/workflows/${file}`)
    const steps = text.match(
      /go-version-file: runtime\/go\.mod\n\s+cache-dependency-path: runtime\/go\.sum/gu,
    )
    assert.equal(steps?.length ?? 0, (text.match(/actions\/setup-go@/gu) ?? []).length, file)
  }
  assert.match(
    read('.github/workflows/workspace-tests.yml'),
    /if: matrix\.part != 'rest'\n\s+working-directory: runtime\n\s+run: go build -o "\$RUNNER_TEMP\/guard" \.\/cmd\/guard/u,
  )
})
