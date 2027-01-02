/** The app guard on names that are spelled like the app folder: branches, labels and other names (issue 195). */
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ran } from './app-guard/app-guard-support.js'
import { existingRepo, type Repo, withRepo } from './create/repo-kinds.js'

/** Ordinary work of a team whose branch, label or target is called agents or agents/... */
const passing = [
  ...['git checkout -b agents/new', 'git checkout -qb agents/new main', 'git checkout -B agents'],
  ...['git checkout --orphan agents', 'git checkout --track origin/agents/new'],
  ...[
    'git checkout agents/new',
    'git checkout -q agents/new',
    'git fetch && git checkout agents/x',
  ],
  ...['git checkout agents/new -- src/shop.ts', 'git checkout agents -- src/shop.ts'],
  ...['git switch agents', 'git switch -c agents/new', 'git switch --detach agents/new'],
  ...['git restore -s agents/new src/shop.ts', 'git restore --source=agents/new src/shop.ts'],
  ...['git worktree add ../x -b agents/y', 'git worktree add -B agents ../x agents/new'],
  ...['git log agents/new', 'git log main..agents', 'git log --oneline agents/new -- src'],
  ...['git log --branches=agents/* -S agents', 'git log --grep=agents --author agents'],
  ...['git diff agents/new', 'git diff main...agents/new --stat', 'git diff agents -- src'],
  ...[
    'git show agents/new',
    'git show agents/new:src/shop.ts',
    'git blame agents/new -- src/shop.ts',
  ],
  ...['git reset --hard agents/new', 'git rev-parse agents', 'git rev-list --count agents/new'],
  ...['git merge-base main agents', 'git ls-tree -r agents/new', 'git archive -o x.tar agents/new'],
  ...['git cherry-pick agents/x', 'git cherry-pick -x agents/x', 'git revert agents/x'],
  ...['git branch -D agents', 'git branch agents/new main', 'git merge --no-ff agents/new'],
  ...['git rebase --onto main agents/old agents/new', 'git tag agents/v1 agents/new'],
  ...['git fetch origin agents:agents', 'git pull origin agents', 'git push -u origin agents/new'],
  ...[
    'git push origin HEAD:agents/new',
    'git push origin --delete agents',
    'git stash branch agents/x',
    'git push --force-with-lease=agents/new origin agents/new',
    'git checkout -bagents/new',
    'git switch -cagents/new',
  ],
  ...[
    'git grep needle agents/new -- src',
    'git -C src log agents/new',
    'git bisect start agents/new',
  ],
  ...[
    'gh run list --branch agents/new',
    'gh run list --branch=agents',
    'gh issue list --label agents',
  ],
  ...[
    'gh pr list -l agents -B agents',
    'gh pr edit 7 --add-label "agents,bug"',
    'gh pr checkout agents/x',
  ],
  ...['gh pr create --head agents/new --base agents', 'gh workflow run ci.yml --ref agents/new'],
  ...[
    'gh label create agents',
    'kubectl get pods -n agents',
    'kubectl logs web --namespace=agents',
  ],
  ...['helm list -n agents', 'make agents', 'make -j4 agents test', 'pytest -k agents'],
]

/** Calls with the same programs that name the app folder or a file in it. */
const refused = [
  ...['git checkout -- agents', 'git checkout agents', 'git checkout main agents/app'],
  ...[
    'git checkout main -- agents/gone.ts',
    'git checkout agents/package.json',
    'git checkout .//agents',
  ],
  ...['git checkout agents/gone.ts', 'git checkout main agents/gone.ts', "git checkout 'agents/*'"],
  ...[
    'git restore agents',
    'git restore -s agents/new agents',
    'git restore --source main agents/gone.ts',
  ],
  ...[
    'git worktree add agents/wt',
    'git worktree add -b x agents/wt',
    'git worktree remove agents/wt',
  ],
  ...[
    'git log -- agents',
    'git log agents',
    'git log agents/app',
    'git log main -- agents/gone.ts',
  ],
  ...[
    'git log -p agents/new -- agents',
    'git log -L 1,5:agents/package.json',
    'git log ":(top)agents"',
  ],
  ...['git diff agents/package.json', 'git diff main agents', 'git diff --output agents/new.patch'],
  ...[
    'git show main:agents/package.json',
    'git show agents/new:agents/package.json',
    'git show :agents/x',
  ],
  ...[
    'git cat-file -p main:agents/package.json',
    'git blame agents/package.json',
    'git add agents/new',
  ],
  ...[
    'git reset agents',
    'git reset main agents/gone.ts',
    'git rm -r agents',
    'git mv agents other',
  ],
  ...['git archive main agents', 'git ls-tree main agents/', 'git format-patch -o agents/out main'],
  ...[
    'git grep needle agents',
    'git grep needle main -- agents/gone.ts',
    'git grep x main:agents/app',
  ],
  ...[
    'git merge -F agents/note.md x',
    'git tag --file=agents/note.md v1',
    'git subtree add --prefix agents ../x main',
    'git commit -S agents/app -m x',
    'git bisect run cat agents/package.json',
    'git -C agents switch main',
    'git --work-tree agents status',
  ],
  ...[
    'git rebase --exec "cat agents/package.json" main',
    'git stash push agents',
    'git commit agents',
  ],
  ...['git switch main && cat agents/package.json', 'git fetch origin agents > agents/out.txt'],
  ...['gh pr create -F agents/note.md', 'gh pr comment 7 --body-file agents/note.md'],
  ...['gh release upload v1 agents/package.json', 'gh run download 7 -D agents/out'],
  ...['kubectl apply -f agents/deploy.yaml', 'kubectl apply -n x -f agents', 'make -C agents test'],
  ...['make agents/package.json', 'make -f agents/Makefile', 'pytest agents', 'cat agents'],
]

/** An existing repository whose index holds a file of the app that is no longer on the disk. */
async function withGoneFile(): Promise<Repo> {
  const repo = await existingRepo()
  const gone = repo.write('agents/gone.ts', 'export {}\n')
  execFileSync('git', ['-C', repo.top, 'add', 'agents/gone.ts'])
  rmSync(gone)
  return repo
}

void test('AC-87: a branch, a label, a namespace or a target that is called like the app folder is a name, and no call with it is refused', () =>
  withRepo(withGoneFile, (repo) => {
    const wrong = passing.filter((command) => ran(command, repo.top) !== undefined)
    assert.deepEqual(wrong, [])
  }))

void test('AC-84: the same programs are refused when they name the app folder or a file in it', () =>
  withRepo(withGoneFile, (repo) => {
    const wrong = refused.filter((command) => ran(command, repo.top) === undefined)
    assert.deepEqual(wrong, [])
  }))

void test('AC-87: a word that may be a branch and a file is taken as git takes it: as the file while there is one', () =>
  withRepo(withGoneFile, (repo) => {
    const verbs = ['log', 'diff', 'show', 'reset', 'checkout']
    for (const verb of verbs) assert.equal(ran(`git ${verb} agents/new`, repo.top), undefined, verb)
    repo.write('agents/new', '')
    for (const verb of verbs)
      assert.match(ran(`git ${verb} agents/new`, repo.top) ?? 'passed', /^Nothing was read/u, verb)
    for (const command of [
      'git switch agents/new',
      'git log agents/new --',
      'git log agents/new -- src',
    ])
      assert.equal(ran(command, repo.top), undefined, command)
    assert.equal(ran('git log agents/new', join(repo.top, 'src')), undefined)
  }))
