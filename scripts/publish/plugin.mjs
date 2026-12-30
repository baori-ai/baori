import { cpSync, existsSync, readdirSync, rmSync } from 'node:fs'
import { join } from 'node:path'

import { gitEnvironment, PublishRefusal, withClone } from './git.mjs'

const parts = (version) => version.split('.').map(Number)
const newer = (one, other) => {
  const [a, b] = [parts(one), parts(other)]
  const at = a.findIndex((part, index) => part !== b[index])
  return at !== -1 && a[at] > b[at]
}

/** The version of every v<version> tag of the clone. */
const taggedVersions = (run) =>
  run('tag', '--list')
    .split('\n')
    .flatMap((tag) => /^v(\d+\.\d+\.\d+)$/u.exec(tag)?.slice(1) ?? [])

const hasMain = (run) => run('ls-remote', '--heads', 'origin', 'main') !== ''

/** Puts a built copy in the place of everything the clone holds, and gives the id of that tree. */
function stage(folder, run, tree) {
  for (const name of readdirSync(folder))
    if (name !== '.git') rmSync(join(folder, name), { recursive: true, force: true })
  cpSync(tree, folder, { recursive: true, verbatimSymlinks: true })
  run('add', '--all', '--force')
  return run('write-tree')
}

/**
 * Pushes a built plugin as the commit "baori v<version>" with its tag, both or neither and never by force. A repository
 * that holds this very version is left as it is. A tag with another tree, or a newer version, is refused: a released
 * plugin never changes and never goes back.
 */
export function pushPlugin({ tree, remote, version, token, dryRun = false }) {
  if (!existsSync(tree)) throw new PublishRefusal(`${tree} is not there. Build the plugin first.`)
  return withClone(remote, gitEnvironment(token), (folder, run) => {
    const tag = `v${version}`
    const tags = taggedVersions(run)
    if (hasMain(run)) run('checkout', '--quiet', '-B', 'main', 'origin/main')
    const staged = stage(folder, run, tree)
    if (tags.includes(version)) {
      if (run('rev-parse', `${tag}^{tree}`) === staged) return 'unchanged'
      throw new PublishRefusal(
        `The tag ${tag} holds another plugin than this build. A released plugin never changes: release a new version.`,
      )
    }
    const ahead = tags.find((one) => newer(one, version))
    if (ahead !== undefined)
      throw new PublishRefusal(`The repository is at v${ahead}, which is newer than ${tag}.`)
    if (dryRun) return 'would push'
    run('commit', '--quiet', '--allow-empty', '--message', `baori ${tag}`)
    run('tag', tag)
    run('push', '--quiet', '--atomic', 'origin', 'HEAD:refs/heads/main', `refs/tags/${tag}`)
    return 'pushed'
  })
}

/** What keeps a plugin repository from being in step with a released version, or nothing. */
export function syncProblem({ remote, version, token }) {
  return withClone(remote, gitEnvironment(token), (_folder, run) => {
    const tag = `v${version}`
    if (!hasMain(run)) return `it is empty, and baori is at ${tag}`
    if (!taggedVersions(run).includes(version)) return `it has no ${tag}, so it is behind`
    if (run('rev-parse', `${tag}^{commit}`) !== run('rev-parse', 'origin/main'))
      return `its main is not ${tag}`
    return undefined
  })
}
