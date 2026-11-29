import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

/** The file list npm pack gives for the package folder, read with --dry-run so nothing is written. */
export function packedFiles(pkg: string): string[] {
  const ran = spawnSync('npm', ['pack', '--dry-run', '--json', '--ignore-scripts'], {
    cwd: pkg,
    encoding: 'utf8',
    env: { ...process.env, NODE_OPTIONS: '' },
  })
  if (ran.status !== 0) throw new Error(`npm pack --dry-run failed: ${ran.stderr}`)
  const said = JSON.parse(ran.stdout) as
    { files: { path: string }[] }[] | Record<string, { files: { path: string }[] }>
  const first = Array.isArray(said) ? said[0] : Object.values(said)[0]
  return (first?.files ?? []).map((file) => file.path)
}

/** The packages the installed baori needs beside it, taken from this workspace's own install. */
const dependencies = [
  '@baori/contract',
  '@baori/signer',
  '@baori/view',
  '@standard-schema/spec',
  'yaml',
]

/**
 * The packed baori, as npm install lays it out in a folder outside this repository: only the files npm pack lists,
 * under node_modules/baori, with its dependencies linked beside it. No runtime/ folder is anywhere near it.
 */
export function installedOutside(pkg: string): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-deploy-outside-'))
  const installed = join(root, 'node_modules', 'baori')
  for (const file of packedFiles(pkg)) {
    mkdirSync(dirname(join(installed, file)), { recursive: true })
    cpSync(join(pkg, file), join(installed, file))
  }
  const workspace = join(pkg, '..', '..', 'node_modules')
  for (const name of dependencies) {
    mkdirSync(dirname(join(root, 'node_modules', name)), { recursive: true })
    symlinkSync(realpathSync(join(workspace, name)), join(root, 'node_modules', name), 'dir')
  }
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}
