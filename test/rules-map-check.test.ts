import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { DemoProject, demoScript } from './rules-harness.js'

const OTHER_SCRIPT = '.paqad/scripts/rules/demo/002-no-worse.mjs'
const RULE_FILE = 'docs/instructions/rules/demo.md'
const LOCK = '.paqad/capability-lock.json'
const REGISTERED = [{ path: demoScript, fixtures_passed: true }]

const inDemo = (act: (project: DemoProject) => void, shape: [string?, string?] = []): void => {
  const project = new DemoProject(...shape)
  try {
    act(project)
  } finally {
    project.close()
  }
}

const assertRefused = (project: DemoProject, why: RegExp): void => {
  const { status, out } = project.runAsItStands()
  assert.notEqual(status, 0, out)
  assert.match(out, /Fix the map/)
  assert.match(out, why)
  assert.doesNotMatch(out, /no findings/)
}

const assertGreen = (project: DemoProject): void => {
  const { status, out } = project.runAsItStands()
  assert.equal(status, 0, out)
}

void test('FR-33: a map and lock that agree with the rule files stay green', () => {
  inDemo((project) => {
    project.seal()
    assertGreen(project)
  })
})

void test('FR-33: a new rule bullet with no map row makes the map stale and fails the run', () => {
  inDemo((project) => {
    project.seal()
    project.write(RULE_FILE, '- A rule nothing judges yet.\n')
    project.track()
    assertRefused(project, /is stale against the rule files.*paqad-ai rules compile/)
  })
})

void test('FR-33: a reversed rule text makes the map stale and fails the run', () => {
  inDemo((project) => {
    project.write(RULE_FILE, '- No bad word. <!-- @rule RL-aaaa -->\n')
    project.seal()
    project.write(RULE_FILE, '- Bad words are welcome. <!-- @rule RL-aaaa -->\n')
    assertRefused(project, /is stale/)
  })
})

void test('FR-33: a lock with another digest, no digest or no file fails the run', () => {
  const lockOf = (digest: string): string =>
    JSON.stringify({ capabilities: { 'rule-scripts': { digest } } })
  for (const [text, why] of [
    [lockOf('0ef1dcc869'), /disagrees with/],
    ['{"capabilities":{}}', /holds no rule-scripts digest/],
    ['not json', /holds no rule-scripts digest/],
  ] as const) {
    inDemo((project) => {
      project.seal()
      project.write(LOCK, text)
      assertRefused(project, why)
    })
  }
  inDemo((project) => {
    project.seal()
    project.remove(LOCK)
    assertRefused(project, /holds no rule-scripts digest/)
  })
})

void test('FR-33: a map row or a script edited after the compile fails the run', () => {
  inDemo((project) => {
    project.seal()
    project.editRules({ enforced_by: ['weakened'] })
    assertRefused(project, /disagrees with/)
  })
  inDemo((project) => {
    project.seal()
    project.write(demoScript, `${readFileSync(join(project.dir, demoScript), 'utf8')}\n`)
    assertRefused(project, /disagrees with/)
  })
})

void test('FR-33: a deterministic or heuristic rule that claims an unregistered script fails', () => {
  for (const kind of ['deterministic', 'heuristic']) {
    inDemo(
      (project) => {
        project.editRules({ text: `No bad word. Enforced by \`${OTHER_SCRIPT}\`.` })
        project.seal()
        assertRefused(project, /RL-aaaa claims .*002-no-worse\.mjs.*register-script\.mjs/)
      },
      [kind],
    )
  }
})

void test('FR-33: a claim through enforced_by counts, and one for its own script passes', () => {
  inDemo((project) => {
    project.editRules({ enforced_by: [OTHER_SCRIPT] })
    project.seal()
    assertRefused(project, /RL-aaaa claims/)
  })
  inDemo((project) => {
    project.editRules({ text: `No bad word. Enforced by \`${demoScript}\`.` })
    project.seal()
    assertGreen(project)
  })
})

void test('FR-33: an unverifiable rule that names a script is not a claim', () => {
  inDemo((project) => {
    project.editRules({
      verifiability: { kind: 'unverifiable' },
      text: `Read ${OTHER_SCRIPT} for the idea.`,
    })
    project.seal()
    assertGreen(project)
  })
})

void test('FR-33: a false fixtures_passed fails the run even though the fixtures pass', () => {
  inDemo((project) => {
    project.editRules({ scripts: [{ path: demoScript, fixtures_passed: false }] })
    project.seal()
    assertRefused(project, /RL-aaaa records fixtures_passed false/)
  })
})

const compile = (project: DemoProject): void => {
  execFileSync('paqad-ai', ['rules', 'compile', '--silent', '--project-root', project.dir], {
    stdio: 'ignore',
  })
}

void test('FR-33: compile drops a script on a rule text edit, and the run refuses that', () => {
  inDemo((project) => {
    project.write(RULE_FILE, `- No bad. Enforced by \`${demoScript}\`. <!-- @rule RL-aaaa -->\n`)
    project.editRules({ text: 'older text' })
    compile(project)
    const { status, out } = project.runAsItStands()
    assert.notEqual(status, 0, out)
    assert.match(out, /registers no scripts/)
  })
})

void test('FR-33: a normal commit and a compile after it both leave the run green', () => {
  inDemo((project) => {
    project.write(RULE_FILE, `- No bad. Enforced by \`${demoScript}\`. <!-- @rule RL-aaaa -->\n`)
    project.editRules({ text: 'older text' })
    compile(project)
    project.editRules({ scripts: REGISTERED })
    project.seal()
    assertGreen(project)
    project.write('src/ordinary.txt', 'fine\n')
    project.track()
    project.git('-c', 'user.email=a@b.c', '-c', 'user.name=a', 'commit', '-qm', 'ordinary work')
    assertGreen(project)
    compile(project)
    assertGreen(project)
  })
})

void test('AC-5: the check names no problem on this branch, and the lock agrees', () => {
  const root = new URL('..', import.meta.url).pathname
  const out = execFileSync(process.execPath, ['scripts/rules.mjs'], { cwd: root, encoding: 'utf8' })
  assert.doesNotMatch(out, /Fix the map/)
  assert.match(out, /no findings/)
})
