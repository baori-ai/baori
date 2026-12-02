// Shared by the plugin build suites: the stand-in paqad-ai package packed as npm packs it, its pin, a small
// packages folder and the typed build script. Nothing here reaches the registry.
import { execFileSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

interface Pin {
  version: string
  integrity: string
  fingerprint: string
}
export interface BuildOptions {
  tarball?: string
  paqadDir?: string
  outDir: string
  pinFile?: string
  packagesDir?: string
  pluginDir?: string
  shapesFile?: string
  toolList?: string[]
  standIn?: boolean
}
interface BuildApi {
  buildPlugin(options: BuildOptions): Promise<{ version: string; hosts: string[] }>
  treeFingerprint(dir: string): string
  builtFiles(dir: string): string[]
  skillProblems(options: { pluginDir: string; toolNames: string[] }): Promise<string[]>
}
type Release = Record<'integrityOf', (tarball: string) => string>

export const repo = join(import.meta.dirname, '..', '..')
const standInDir = join(repo, 'test/__fixtures__/paqad-package')
const script = '../../scripts/plugin-build.mjs'
const releaseModule = '../../plugins/build/release.mjs'
export const build = (await import(script)) as BuildApi
const release = (await import(releaseModule)) as Release

/** A tarball of a copy of the stand-in package, changed by edit, packed with the system tar like npm pack. */
export function packStandIn(
  scratch: string,
  edit: (dir: string) => void = () => undefined,
): string {
  const parent = mkdtempSync(join(scratch, 'package-'))
  const dir = join(parent, 'package')
  cpSync(standInDir, dir, { recursive: true })
  edit(dir)
  const tarball = join(mkdtempSync(join(scratch, 'tgz-')), 'paqad-ai.tgz')
  execFileSync('tar', ['-czf', tarball, '-C', parent, 'package'], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  return tarball
}

/** The pin of a packed package: its version, the sha512 of the tarball and the fingerprint of its tree. */
export const pinOf = (
  tarball: string,
  packageDir = standInDir,
  version = '0.0.0-stand-in',
): Pin => ({
  version,
  integrity: release.integrityOf(tarball),
  fingerprint: build.treeFingerprint(packageDir),
})

/** A pin written to a file of its own, for buildPlugin's pinFile. */
export function pinFileOf(scratch: string, pin: Partial<Pin>): string {
  const file = join(mkdtempSync(join(scratch, 'pin-')), 'paqad-pin.json')
  writeFileSync(file, JSON.stringify(pin))
  return file
}

/** A small packages folder: the build copies bin, dist and package.json of baori and mcp. */
export function fakePackages(scratch: string): string {
  const dir = mkdtempSync(join(scratch, 'packages-'))
  for (const name of ['baori', 'mcp']) {
    for (const part of ['bin', 'dist']) {
      mkdirSync(join(dir, name, part), { recursive: true })
      writeFileSync(join(dir, name, part, 'x.js'), '')
    }
    writeFileSync(join(dir, name, 'package.json'), JSON.stringify({ name, version: '1.2.3' }))
    if (name === 'baori') {
      writeFileSync(join(dir, name, 'runtime-pin.json'), '{"pin":"stand-in"}\n')
      writeFileSync(join(dir, name, 'release-key.pub'), 'stand-in key\n')
    }
  }
  return dir
}
