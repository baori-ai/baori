#!/usr/bin/env node
import { existsSync, renameSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { parseArgs } from 'node:util'

import { checkVerified, explain, verifiedFormat } from '@baori/contract'
import {
  connectorFindings,
  listingEntry,
  listingText,
  sandboxedFindings,
  staleProblem,
  submissionProblem,
  withEntry,
} from 'baori/connector'
import { format, resolveConfig } from 'prettier'

import * as pack from './listing-package.mjs'

const root = join(import.meta.dirname, '..')
const usage =
  'npm run listing:add -- <name>@<version> [--from <tarball>] [--file <path>]\n' +
  'npm run listing:check -- [--from <tarball>]... [--file <path>]'

const options = { from: { type: 'string', multiple: true }, file: { type: 'string' } }
const { positionals, values } = parseArgs({ options, allowPositionals: true })
const [command, spec] = positionals
const file = resolve(values.file ?? join(root, 'verified-packages.json'))
const given = (values.from ?? []).map((path) => resolve(path))

const say = (line) => process.stdout.write(`${line}\n`)

function readListing() {
  if (!existsSync(file)) return { format: verifiedFormat, packages: [] }
  const checked = checkVerified(pack.readJson(file))
  if (!checked.ok)
    throw new Error(`${file} is not a verified-packages file: ${explain(checked.problems)}`)
  return checked.value
}

async function writeListing(listing) {
  const text = await format(listingText(listing), {
    ...(await resolveConfig(file)),
    filepath: file,
  })
  writeFileSync(`${file}.tmp`, text)
  renameSync(`${file}.tmp`, file)
}

async function suiteOn(folder, source) {
  const findings = source.kind === 'npm' ? sandboxedFindings(folder) : connectorFindings(folder)
  return listingEntry(folder, source, findings)
}

function located(name, version, into) {
  const ours = pack.workspaceFolder(name)
  if (ours !== undefined && given.length === 0)
    return { folder: ours, source: { kind: 'repository' } }
  const tarball = pack.tarballFor({ name, version, given, into })
  if (tarball === undefined) return { problem: `no tarball of ${name}@${version} was given` }
  const folder = pack.unpacked(tarball, into)
  return { folder, source: { kind: 'npm', integrity: pack.integrityOf(tarball) } }
}

function sameRelease(folder, name, version) {
  const manifest = pack.readJson(join(folder, 'package.json'))
  if (manifest.name === name && (version === undefined || manifest.version === version))
    return undefined
  return `the package is ${manifest.name}@${manifest.version}, not ${name}@${version}`
}

async function add() {
  const { name, version } = pack.splitSpec(spec ?? '')
  const listing = readListing()
  const into = pack.scratch()
  try {
    const where = located(name, version, into)
    if (where.problem !== undefined) return refuse(name, [where.problem])
    const named = submissionProblem(name, where.source, listing)
    if (named !== undefined) return refuse(name, [named])
    const other = sameRelease(where.folder, name, version)
    if (other !== undefined) return refuse(name, [other])
    const listed = await suiteOn(where.folder, where.source)
    if ('findings' in listed)
      return refuse(
        name,
        listed.findings.map(({ sentence }) => sentence),
      )
    const stale = staleProblem(listed.entry, listing)
    if (stale !== undefined) return refuse(name, [stale])
    await writeListing(withEntry(listing, listed.entry))
    say(`Listed ${listed.entry.name}@${listed.entry.version}: the conformance suite passed.`)
    return 0
  } finally {
    pack.drop(into)
  }
}

function refuse(name, why) {
  say(`Not listed: ${name}. ${file} is unchanged.`)
  for (const line of why) say(`  ${line}`)
  return 1
}

const canonical = (value) =>
  JSON.stringify(value, (_, inner) =>
    inner !== null && typeof inner === 'object' && !Array.isArray(inner)
      ? Object.fromEntries(Object.entries(inner).sort(([a], [b]) => (a < b ? -1 : 1)))
      : inner,
  )

function whereOf(entry, listing, into) {
  if (entry.source.kind !== 'repository') {
    const named = submissionProblem(entry.name, entry.source, listing)
    return named === undefined ? located(entry.name, entry.version, into) : { problem: named }
  }
  const folder = pack.workspaceFolder(entry.name)
  if (folder !== undefined) return { folder, source: entry.source }
  return { problem: 'it says this repository, and no workspace package has its name' }
}

async function entryProblems(entry, listing) {
  const into = pack.scratch()
  try {
    const where = whereOf(entry, listing, into)
    if (where.problem !== undefined) return [where.problem]
    const other = sameRelease(where.folder, entry.name, entry.version)
    if (other !== undefined) return [other]
    const listed = await suiteOn(where.folder, where.source)
    if ('findings' in listed) return listed.findings.map(({ sentence }) => sentence)
    if (canonical(listed.entry) === canonical(entry)) return []
    return ['it differs from the entry the suite gives now. Run npm run listing:add again.']
  } finally {
    pack.drop(into)
  }
}

async function check() {
  const listing = readListing()
  const failed = []
  for (const entry of listing.packages) {
    for (const why of await entryProblems(entry, listing))
      failed.push(`${entry.name}@${entry.version}: ${why}`)
  }
  const names = new Set(listing.packages.map(({ name }) => name))
  for (const folder of pack.workspaceConnectors()) {
    const { name } = pack.readJson(join(folder, 'package.json'))
    if (!names.has(name))
      failed.push(`${name}: a connector package of this repository is not listed`)
  }
  for (const line of failed) say(line)
  say(
    failed.length === 0
      ? `All ${String(listing.packages.length)} listed packages pass the suite.`
      : 'listing:check failed.',
  )
  return failed.length === 0 ? 0 : 1
}

const commands = { add, check }
if (!(command in commands) || (command === 'add' && spec === undefined)) {
  say(usage)
  process.exit(2)
}
process.exit(await commands[command]())
