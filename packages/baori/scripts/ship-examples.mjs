// Runs at prepack: copies the five L3 examples into packages/baori/examples/ so baori create --example
// can copy them with no network call (FR-15). Only what a fresh project needs is kept: no node_modules,
// no .baori run state, no tests, no .env (only .env.example) and no live key.
import {
  cpSync,
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { join, sep } from 'node:path'
import process from 'node:process'
import { URL, fileURLToPath } from 'node:url'

const own = fileURLToPath(new URL('..', import.meta.url))
const repo = join(own, '..', '..')
const out = join(own, 'examples')

export const examples = [
  'acme-shop',
  'ask-the-handbook',
  'lead-follow-up',
  'meeting-follow-up',
  'support-triage',
]

const skippedFolders = new Set(['node_modules', '.baori', 'storage', 'tests', 'coverage', 'dist'])
const skippedFile = /(?:\.tsbuildinfo|\.log|\.DS_Store)$/u
const liveKey =
  /sk-ant-[A-Za-z0-9_-]{10,}|sk-[A-Za-z0-9]{32,}|xox[abp]-[A-Za-z0-9-]{10,}|ghp_[A-Za-z0-9]{20,}/u

function kept(path) {
  const parts = path.split(sep)
  const name = parts.at(-1) ?? ''
  if (parts.some((part) => skippedFolders.has(part))) return false
  if (skippedFile.test(name)) return false
  return name === '.env.example' || !name.startsWith('.env')
}

/** The version of the workspace package a created project asks for in place of the "*" of the repository. */
function versionOf(name) {
  const folder = name === 'baori' ? 'baori' : name.replace(/^@baori\//u, '')
  const file = join(repo, 'packages', folder, 'package.json')
  return JSON.parse(readFileSync(file, 'utf8')).version
}

function pinned(dependencies) {
  if (dependencies === undefined) return undefined
  return Object.fromEntries(
    Object.entries(dependencies).map(([name, range]) => [
      name,
      range === '*' && (name === 'baori' || name.startsWith('@baori/')) ? versionOf(name) : range,
    ]),
  )
}

function rewritePackageJson(file) {
  const pkg = JSON.parse(readFileSync(file, 'utf8'))
  const scripts = Object.fromEntries(
    Object.entries(pkg.scripts ?? {}).filter(([key]) => key !== 'test'),
  )
  const next = { ...pkg, scripts }
  const dependencies = pinned(pkg.dependencies)
  const devDependencies = pinned(pkg.devDependencies)
  if (dependencies !== undefined) next.dependencies = dependencies
  if (devDependencies !== undefined) next.devDependencies = devDependencies
  writeFileSync(file, `${JSON.stringify(next, null, 2)}\n`)
}

function files(folder) {
  return readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
}

/**
 * Copies the named examples (all five by default) into examples/, swapping the folder in at the end. npm never packs a
 * .gitignore, so each ships as gitignore and baori create puts the dot back.
 */
export function shipExamples(names = examples) {
  const building = `${out}.building-${String(process.pid)}`
  rmSync(building, { recursive: true, force: true })
  mkdirSync(building, { recursive: true })
  for (const name of names) {
    const from = join(repo, 'examples', name)
    if (!existsSync(join(from, 'agents')))
      throw new Error(`The example ${name} is missing at ${from}. Add it, then run npm pack again.`)
    const to = join(building, name)
    cpSync(from, to, { recursive: true, filter: (source) => kept(source.slice(from.length + 1)) })
    rewritePackageJson(join(to, 'agents', 'package.json'))
    if (existsSync(join(to, '.gitignore')))
      renameSync(join(to, '.gitignore'), join(to, 'gitignore'))
    for (const file of files(to)) {
      if (liveKey.test(readFileSync(file, 'utf8')))
        throw new Error(
          `${file} holds what looks like a live key. Remove it, then run npm pack again.`,
        )
    }
  }
  rmSync(out, { recursive: true, force: true })
  renameSync(building, out)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) shipExamples()
