import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { bin, shopCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

/** Values planted for the env keys of the GitHub package, which no output may name. */
const planted = {
  GITHUB_CLIENT_ID: 'planted-github-client-id-5e2c',
  GITHUB_CLIENT_SECRET: 'planted-github-client-secret-8a1f',
  GITHUB_WEBHOOK_SECRET: 'planted-github-webhook-secret-3d7b',
}

const github = `  github: {
    driver: 'github',
    clientId: env('GITHUB_CLIENT_ID'),
    clientSecret: env('GITHUB_CLIENT_SECRET'),
    repositories: ['octo-example/widgets'],
  },
`

let root = ''
let printed = ''

before(() => {
  root = shopCopy()
  const manifest = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    dependencies: Record<string, string>
  }
  manifest.dependencies['@baori/connector-github'] = '*'
  writeFileSync(join(root, 'package.json'), JSON.stringify(manifest, null, 2))
  const connections = join(root, 'config', 'connections.ts')
  const text = readFileSync(connections, 'utf8')
  writeFileSync(connections, text.replace('  slack: {', `${github}  slack: {`))
  const env = { ...process.env, ...planted }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8', env })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted GitHub client secret or webhook secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.ok(text.includes('"scheme": "github"') || text.includes('"scheme":"github"'))
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(root, env.join(''))
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached the doctor output')
  }
})
