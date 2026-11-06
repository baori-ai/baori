import { execFileSync, spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { stringify } from 'yaml'

const root = fileURLToPath(new URL('..', import.meta.url))
const runner = join(root, 'scripts/rules.mjs')
const SCRIPT = '.paqad/scripts/rules/demo/001-no-bad.mjs'
const FIXTURES = '.paqad/scripts/rules/demo/001-no-bad/__fixtures__'

const flagsBad = (kind: string, scope: string): string => `// @paqad-rule-script
// rule_id: RL-aaaa
// source: docs/rules.md
// kind: ${kind}
// scope: ${scope}
// runtime: node
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'))
const findings = files
  .filter((file) => !file.startsWith('.paqad/'))
  .filter((file) => readFileSync(join(projectRoot, file), 'utf8').includes('BAD'))
  .map((file) => ({ file, line: 3, message: 'Holds the bad word.', severity: 'info' }))
process.stdout.write(JSON.stringify({ rule_id: 'RL-aaaa', kind: '${kind}', findings }))
`

export interface Outcome {
  readonly status: number | null
  readonly out: string
}

export class DemoProject {
  readonly dir = mkdtempSync(join(tmpdir(), 'baori-rules-'))

  constructor(kind = 'deterministic', scope = 'changed-files') {
    this.git('init', '-q')
    this.write('docs/rules.md', '- No bad word.\n')
    this.write(SCRIPT, flagsBad(kind, scope))
    this.write(`${FIXTURES}/pass/ok.txt`, 'fine\n')
    this.write(`${FIXTURES}/fail/bad.txt`, 'BAD\n')
    this.register(SCRIPT, kind, scope)
    this.track()
  }

  git(...args: string[]): void {
    execFileSync('git', args, { cwd: this.dir, stdio: 'ignore' })
  }

  write(path: string, text: string): void {
    mkdirSync(dirname(join(this.dir, path)), { recursive: true })
    writeFileSync(join(this.dir, path), text)
  }

  remove(path: string): void {
    rmSync(join(this.dir, path), { recursive: true })
  }

  track(): void {
    this.git('add', '-A')
  }

  register(path: string, kind = 'deterministic', scope = 'changed-files'): void {
    const script = { path, kind, runtime: 'node', scope, fixtures_passed: true }
    const rule = {
      id: 'RL-aaaa',
      source: 'docs/rules.md',
      text: 'No bad word.',
      text_hash: 'a',
      verifiability: { kind },
      enforced_by: [],
      scripts: [script],
    }
    const map = {
      schema_version: 1,
      generated_at: '2026-11-06T00:00:00.000Z',
      rule_files_hash: 'sha256-a',
      rules: [rule],
    }
    this.write('docs/instructions/rules/rule-script-map.yml', stringify(map))
  }

  run(env: NodeJS.ProcessEnv = process.env): Outcome {
    const { status, stdout, stderr } = spawnSync(process.execPath, [runner, this.dir], {
      encoding: 'utf8',
      env,
    })
    return { status, out: stdout + stderr }
  }

  close(): void {
    rmSync(this.dir, { recursive: true, force: true })
  }
}

export const demoScript = SCRIPT
export const demoFixtures = FIXTURES
