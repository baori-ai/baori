import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'

const root = join(import.meta.dirname, '..')

export const scratch = () => mkdtempSync(join(tmpdir(), 'baori-listing-'))

export const drop = (folder) => rmSync(folder, { recursive: true, force: true })

export const readJson = (path) => JSON.parse(readFileSync(path, 'utf8'))

export function integrityOf(tarball) {
  return `sha512-${createHash('sha512').update(readFileSync(tarball)).digest('base64')}`
}

export function splitSpec(spec) {
  const at = spec.lastIndexOf('@')
  if (at <= 0) return { name: spec, version: undefined }
  return { name: spec.slice(0, at), version: spec.slice(at + 1) }
}

export function fetchTarball(name, version, into) {
  const out = execFileSync('npm', ['pack', `${name}@${version}`, '--pack-destination', into], {
    cwd: into,
    encoding: 'utf8',
  })
  return join(into, out.trim().split('\n').at(-1))
}

export function unpacked(tarball, into) {
  const folder = join(into, 'unpacked')
  mkdirSync(folder, { recursive: true })
  execFileSync('tar', ['-xzf', tarball, '-C', folder])
  const [top] = readdirSync(folder)
  return join(folder, top ?? 'package')
}

export function tarballFor({ name, version, given, into }) {
  const wanted = `${name.replace(/^@/, '').replace('/', '-')}-${version}.tgz`
  const found = given.find((path) => basename(path) === wanted)
  if (found !== undefined) return found
  if (given.length > 0) return undefined
  return fetchTarball(name, version, into)
}

export const workspaceConnectors = () =>
  readJson(join(root, 'package.json'))
    .workspaces.filter((path) => /^packages\/connector-/.test(path))
    .map((path) => join(root, path))
    .filter((folder) => existsSync(join(folder, 'package.json')))

export const workspaceFolder = (name) =>
  workspaceConnectors().find((folder) => readJson(join(folder, 'package.json')).name === name)

export const canonical = (value) =>
  JSON.stringify(value, (_, inner) =>
    inner !== null && typeof inner === 'object' && !Array.isArray(inner)
      ? Object.fromEntries(Object.entries(inner).sort(([a], [b]) => (a < b ? -1 : 1)))
      : inner,
  )

export function sameRelease(folder, name, version) {
  const manifest = readJson(join(folder, 'package.json'))
  if (manifest.name === name && (version === undefined || manifest.version === version))
    return undefined
  return `the package is ${manifest.name}@${manifest.version}, not ${name}@${version}`
}
