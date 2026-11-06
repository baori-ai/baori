import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import { DemoProject, demoFixtures, demoScript, type Outcome } from './rules-harness.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const CRASHES = "process.stderr.write('cannot parse a.tsx\\n'); process.exit(2)\n"
const SWALLOWS = `// @paqad-rule-script
// rule_id: RL-aaaa
// source: docs/rules.md
// kind: deterministic
// scope: changed-files
// runtime: node
import { readFileSync } from 'node:fs'
const { files } = JSON.parse(readFileSync(0, 'utf8'))
const findings = files
  .filter((file) => file === 'bad.txt')
  .map((file) => ({ file, line: 1, message: 'Holds the bad word.', severity: 'high' }))
if (files.includes('src/broken.txt')) process.stderr.write('cannot parse src/broken.txt\\n')
process.stdout.write(JSON.stringify({ rule_id: 'RL-aaaa', kind: 'deterministic', findings }))
`

const withProject = (
  prepare: (project: DemoProject) => void,
  check: (outcome: Outcome) => void,
  shape: [string?, string?] = [],
): void => {
  const project = new DemoProject(...shape)
  try {
    prepare(project)
    check(project.run())
  } finally {
    project.close()
  }
}

const seed = (project: DemoProject): void => {
  project.write('src/a.txt', 'BAD\n')
  project.track()
}

const assertSeeded = ({ status, out }: Outcome): void => {
  assert.notEqual(status, 0, out)
  assert.match(out, /src\/a\.txt:3 RL-aaaa Holds the bad word\./)
  assert.match(out, /Fix the code/)
  assert.doesNotMatch(out, /Fix the script/)
}

void test('AC-2: the finished branch has no finding with no baseline', () => {
  const { status, stdout, stderr } = spawnSync(process.execPath, ['scripts/rules.mjs'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(status, 0, stdout + stderr)
})

void test('AC-5: a clean project with judged fixtures exits zero', () => {
  withProject(
    () => undefined,
    ({ status, out }) => {
      assert.equal(status, 0, out)
    },
  )
})

void test('AC-5: AC-6: a tracked finding exits non-zero and names file, line and rule', () => {
  withProject(seed, assertSeeded)
})

void test('FR-34: a heuristic rule that only warns in the runner blocks here too', () => {
  withProject(seed, assertSeeded, ['heuristic'])
})

void test('AC-6: a whole-tree script gets the same tracked files', () => {
  withProject(seed, assertSeeded, ['deterministic', 'whole-tree'])
})

void test('AC-5: AC-6: a pass fixture that reports a finding is a script problem', () => {
  withProject(
    (project) => {
      project.write(`${demoFixtures}/pass/ok.txt`, 'BAD\n')
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /Fix the script/)
      assert.match(out, /001-no-bad\.mjs: fixture pass\/ok\.txt/)
      assert.doesNotMatch(out, /Fix the code/)
    },
  )
})

void test('AC-5: AC-6: a fail fixture that reports none is a script problem', () => {
  withProject(
    (project) => {
      project.write(`${demoFixtures}/fail/bad.txt`, 'fine\n')
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /001-no-bad\.mjs: fixture fail\/bad\.txt/)
    },
  )
})

for (const side of ['pass', 'fail']) {
  void test(`AC-6: a script with no ${side} fixtures fails the run`, () => {
    withProject(
      (project) => {
        project.remove(`${demoFixtures}/${side}`)
      },
      ({ status, out }) => {
        assert.notEqual(status, 0, out)
        assert.match(out, /001-no-bad\.mjs: needs both pass and fail fixtures/)
      },
    )
  })
}

void test('AC-5: AC-6: a script that crashes never counts as no findings', () => {
  withProject(
    (project) => {
      project.write(demoScript, `// @paqad-rule-script\n${CRASHES}`)
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /001-no-bad\.mjs: did not run/)
      assert.match(out, /cannot parse a\.tsx/)
    },
  )
})

void test('INV-3: AC-6: a script that writes to stderr and exits zero never reads green', () => {
  withProject(
    (project) => {
      project.write(demoScript, SWALLOWS)
      project.write('src/broken.txt', 'fine\n')
      project.track()
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /001-no-bad\.mjs: wrote to stderr: cannot parse src\/broken\.txt/)
      assert.match(out, /Fix the script/)
      assert.doesNotMatch(out, /no findings/)
    },
  )
})

void test('AC-6: a registered script gone from disk fails the run', () => {
  withProject(
    (project) => {
      project.remove(demoScript)
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /001-no-bad\.mjs: did not run: script-file-missing/)
    },
  )
})

void test('FR-48: a script on disk that is not registered fails the run', () => {
  withProject(
    (project) => {
      project.write('.paqad/scripts/rules/demo/002-loose.mjs', '')
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /002-loose\.mjs: on disk but not registered/)
    },
  )
})

void test('AC-6: a project with no rule map fails rather than passing empty', () => {
  withProject(
    (project) => {
      project.remove('docs/instructions/rules/rule-script-map.yml')
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /no docs\/instructions\/rules\/rule-script-map\.yml/)
    },
  )
})

void test('INV-3: a project with nothing tracked fails rather than passing empty', () => {
  withProject(
    (project) => {
      project.git('rm', '-rq', '--cached', '.')
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /no tracked files/)
      assert.doesNotMatch(out, /no findings/)
    },
  )
})

void test('INV-3: a rule map with no scripts fails rather than passing empty', () => {
  withProject(
    (project) => {
      project.remove('.paqad/scripts/rules/demo')
      project.write(
        'docs/instructions/rules/rule-script-map.yml',
        'schema_version: 1\ngenerated_at: 2026-11-06T00:00:00.000Z\nrule_files_hash: sha256-a\nrules: []\n',
      )
      project.track()
    },
    ({ status, out }) => {
      assert.notEqual(status, 0, out)
      assert.match(out, /registers no scripts/)
      assert.doesNotMatch(out, /no findings/)
    },
  )
})

void test('AC-6: fail fixtures are left out of the scan, while other paths are not', () => {
  withProject(
    (project) => {
      project.write('src/__fixtures__/fail/a.txt', 'BAD\n')
      project.track()
    },
    ({ status, out }) => {
      assert.equal(status, 0, out)
    },
  )
  withProject(
    (project) => {
      project.write('src/fixtures/fail/a.txt', 'BAD\n')
      project.track()
    },
    ({ status }) => {
      assert.notEqual(status, 0)
    },
  )
})

void test('AC-6: a woff2 file is left out of the scan, while the same bytes elsewhere are not', () => {
  withProject(
    (project) => {
      project.write('fonts/a.woff2', 'BAD\n')
      project.track()
    },
    ({ status, out }) => {
      assert.equal(status, 0, out)
    },
  )
  withProject(
    (project) => {
      project.write('fonts/a.woff', 'BAD\n')
      project.track()
    },
    ({ status }) => {
      assert.notEqual(status, 0)
    },
  )
})

void test('AC-6: FR-51: an untracked file is left out of the scan until it is added', () => {
  const project = new DemoProject()
  try {
    project.write('src/new.txt', 'BAD\n')
    const before = project.run()
    assert.equal(before.status, 0, before.out)
    project.track()
    assert.notEqual(project.run().status, 0)
  } finally {
    project.close()
  }
})

void test('AC-25: with paqad missing the run exits non-zero and names the install step', () => {
  const project = new DemoProject()
  try {
    const { status, out } = project.run({ PATH: '' })
    assert.notEqual(status, 0)
    assert.match(out, /npm install -g paqad-ai/)
  } finally {
    project.close()
  }
})

const IGNORED_ELSEWHERE = [
  'ledger',
  'checks',
  'compliance',
  'tmp',
  'logs',
  'cache',
  'session',
  'context',
  'patterns',
  'theme',
]

void test('AC-3: no pattern in the paqad ignore file can drop a rule fixture', () => {
  const left = execFileSync(
    'git',
    ['ls-files', '--others', '--ignored', '--exclude-standard', '--', '.paqad/scripts/rules'],
    { cwd: root, encoding: 'utf8' },
  )
    .split('\n')
    .filter((file) => file.includes('/__fixtures__/') && !file.endsWith('/.DS_Store'))
  assert.deepEqual(left, [])
  for (const folder of IGNORED_ELSEWHERE) {
    const path = `.paqad/scripts/rules/demo/__fixtures__/fail/${folder}/a.ts`
    const { stdout } = spawnSync('git', ['check-ignore', '-v', path], {
      cwd: root,
      encoding: 'utf8',
    })
    assert.match(stdout, /:!scripts\/rules\/\*\*\/__fixtures__/, folder)
  }
})

void test('AC-3: the ledger fixture of rule 005 is tracked, so a fresh clone has it', () => {
  const ledger =
    '.paqad/scripts/rules/baori/code-shape/005-cross-module-import/__fixtures__/fail/app/finance/agents/ledger/Ledger.ts'
  const { status } = spawnSync('git', ['ls-files', '--error-unmatch', ledger], { cwd: root })
  assert.equal(status, 0)
})
