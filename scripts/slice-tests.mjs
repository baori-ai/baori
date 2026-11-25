// Runs the named test files with the runner of their language. It is the test_single command in
// .paqad/project-profile.yaml, so the paqad slice gate runs a Go test file with `go test -race` on its package,
// from the folder of the nearest go.mod, and passes every other argument, a file or a name pattern, unchanged to
// `tsx --test --test-reporter=tap`.
import { spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import process from 'node:process'

const args = process.argv.slice(2)
const isGo = (arg) => arg.endsWith('_test.go')

const moduleOf = (file) => {
  for (let dir = dirname(file); dir !== '.' && dir !== '/'; dir = dirname(dir)) {
    if (existsSync(join(dir, 'go.mod'))) return dir
  }
  throw new Error(`${file} has no go.mod above it. Fix: name a test file inside a Go module.`)
}

const run = (command, argv, cwd) => spawnSync(command, argv, { stdio: 'inherit', cwd }).status ?? 1

const packages = new Map()
for (const file of args.filter(isGo)) {
  const root = moduleOf(file)
  const list = packages.get(root) ?? new Set()
  list.add(`./${relative(root, dirname(file)) || '.'}`)
  packages.set(root, list)
}

let status = 0
for (const [root, list] of packages) {
  status = run('go', ['test', '-race', ...list], root) || status
}
const rest = args.filter((arg) => !isGo(arg))
if (rest.length > 0 || packages.size === 0) {
  status = run('npx', ['tsx', '--test', '--test-reporter=tap', ...rest]) || status
}
process.exit(status)
