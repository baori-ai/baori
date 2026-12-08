#!/usr/bin/env node
// The chained release: a Paqad release moves the bundled pin and plans the Baori release that includes it.
// The network lives only in fetchRelease (the workflow runs it); tests inject their own fetcher.
import { spawnSync } from 'node:child_process'
import { appendFileSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { isHeld, preLaunchOf } from '../contract-pack/tag.mjs'
import { planRelease } from './notes.mjs'
import {
  fetchRelease,
  pinDecision,
  pinRelease,
  readPin,
  writePin,
  writePinNote,
  writeVersionConstant,
} from './pin.mjs'

const root = join(import.meta.dirname, '..', '..')

/** Every package the chained release publishes. packages/signer is never in it: it is released by hand. */
const NAMES =
  'baori brain connector-airtable connector-calendly connector-confluence connector-email connector-github connector-gohighlevel connector-google-drive connector-google-workspace connector-hubspot connector-intercom connector-jira connector-linear connector-mailchimp connector-microsoft-365 connector-mollie connector-mysql connector-notion connector-perspective connector-postgres connector-s3 connector-sharepoint connector-shopify connector-slack connector-stripe connector-teams connector-telegram connector-twilio connector-whatsapp connector-woocommerce connector-zendesk contract create-baori knowledge-postgres mcp memory-postgres model-anthropic model-compatible model-local model-openai stream-client tokens view'
export const PUBLISH = NAMES.split(' ').map((name) => `packages/${name}`)

export const SIGNER_NOTE =
  'packages/signer is released by hand and is never part of a chained release.'

/** The publish list, refusing any path under packages/signer. */
export function publishList(list = PUBLISH) {
  const signer = list.filter((dir) => /^packages\/signer(\/|$)/.test(dir))
  if (signer.length > 0) {
    throw new Error(`${signer.join(', ')} cannot be published by the chain: ${SIGNER_NOTE}`)
  }
  return [...list]
}

/**
 * The packages a release bumps: the publish list without the held pin-path packages while pre-launch, so the bump,
 * the changed files and the verified-listing re-list all leave them at 1.0.0.
 */
export const releaseList = (list, preLaunch) => list.filter((dir) => !isHeld(dir, preLaunch))

/**
 * Runs the chain. `fetchRelease(version)` returns { tarball, notes, fingerprint, registryIntegrity? }.
 * Returns { action: 'apply' | 'noop', ... } and writes the pin files only for 'apply' when not a dry run.
 */
export async function runChain({
  version,
  fetchRelease,
  pinFile,
  noteFile,
  versionFile,
  baoriVersion,
  ownLevel = 'patch',
  dryRun = false,
  publish = PUBLISH,
  preLaunch = preLaunchOf(root),
}) {
  const pinned = readPin(pinFile)
  const decision = pinDecision(pinned.version, version)
  const list = releaseList(publishList(publish), preLaunch)
  if (decision !== 'apply') {
    return {
      action: 'noop',
      reason: decision,
      message: `Paqad ${version} is ${decision === 'duplicate' ? 'already' : 'older than'} the pinned ${pinned.version}: nothing to do.`,
      publish: list,
    }
  }
  const { pin, notes } = await pinRelease({ version, fetchRelease })
  const plan = planRelease({ baoriVersion, paqadVersion: version, notes: notes ?? '', ownLevel })
  if (!dryRun) {
    writePin(pinFile, pin)
    if (noteFile !== undefined) writePinNote(noteFile, pin)
    writeVersionConstant(versionFile, version)
  }
  return { action: 'apply', dryRun, pin, plan, publish: list, signer: SIGNER_NOTE }
}

const PIN_FILE = 'plugins/baori/paqad-pin.json'
const PIN_NOTE = 'plugins/baori/paqad-pin.md'
const VERSION_FILE = 'packages/baori/src/create/paqad-version.ts'

/**
 * What one workflow run chains, from its env. Only a repository_dispatch with DRY_RUN=false can release; a manual
 * run is always a dry run, and its RELEASE_TYPE input becomes the notes line a dispatch would send.
 */
export function chainInput(env) {
  const manualNotes = env.RELEASE_TYPE ? `Release type: ${env.RELEASE_TYPE}\n` : ''
  return {
    version: env.PAQAD_VERSION ?? '',
    notes: env.PAQAD_NOTES || manualNotes,
    dryRun: env.GITHUB_EVENT_NAME !== 'repository_dispatch' || env.DRY_RUN !== 'false',
  }
}

const LISTING_FILE = 'verified-packages.json'

/**
 * Every file an applied chain run changes: the pin, its note, the version constant, each published package.json, and the
 * verified listing when the run re-listed a package in it.
 */
export const changedFiles = (result) => [
  PIN_FILE,
  PIN_NOTE,
  VERSION_FILE,
  ...result.publish.map((dir) => `${dir}/package.json`),
  ...((result.relisted ?? []).length > 0 ? [LISTING_FILE] : []),
]

/** The names in `names` that the verified listing lists from this repository, in the listing's order. */
export const listedFromRepository = (listing, names) =>
  listing.packages
    .filter((entry) => entry.source.kind === 'repository' && names.includes(entry.name))
    .map((entry) => entry.name)

/**
 * Re-lists each package at `version` through the listing's own add command, which runs the conformance suite and
 * writes the entry. The chain never writes an entry itself. Throws with the listing's output when one fails.
 */
export function relist(names, version, run = runListing) {
  for (const name of names) {
    const { status, output } = run(['add', `${name}@${version}`])
    if (status !== 0) {
      throw new Error(
        `Re-listing ${name}@${version} in ${LISTING_FILE} failed, so no pull request is opened:\n${output}`,
      )
    }
  }
  return names
}

function runListing(args) {
  const result = spawnSync(process.execPath, [join(root, 'scripts/listing.mjs'), ...args], {
    cwd: root,
    encoding: 'utf8',
  })
  return { status: result.status ?? 1, output: `${result.stdout}${result.stderr}`.trim() }
}

const out = (text) => process.stdout.write(`${text}\n`)

/** Bumps each published package.json under `at` to the planned version and returns the package names. */
export function bumpPackages(result, at = root) {
  return result.publish.map((dir) => {
    const file = join(at, dir, 'package.json')
    const manifest = JSON.parse(readFileSync(file, 'utf8'))
    writeFileSync(file, `${JSON.stringify({ ...manifest, version: result.plan.next }, null, 2)}\n`)
    return manifest.name
  })
}

function report(result) {
  out(JSON.stringify(result, null, 2))
  const file = process.env.GITHUB_OUTPUT
  if (file === undefined) return
  const files = result.action === 'apply' ? changedFiles(result).join(' ') : ''
  appendFileSync(
    file,
    `action=${result.action}\nnext=${result.plan?.next ?? ''}\nnote=${result.plan?.note ?? ''}\nfiles=${files}\n`,
  )
}

async function main() {
  const { version, notes, dryRun } = chainInput(process.env)
  const { treeFingerprint } = await import('../../plugins/build/release.mjs')
  const baori = JSON.parse(readFileSync(join(root, 'packages/baori/package.json'), 'utf8'))
  const result = await runChain({
    version,
    dryRun,
    baoriVersion: baori.version,
    ownLevel: process.env.OWN_LEVEL ?? 'patch',
    pinFile: join(root, PIN_FILE),
    noteFile: join(root, PIN_NOTE),
    versionFile: join(root, VERSION_FILE),
    fetchRelease: (wanted) => fetchRelease(wanted, { notes, fingerprintOf: treeFingerprint }),
  })
  if (result.action === 'apply' && !dryRun) {
    const names = bumpPackages(result)
    const listing = JSON.parse(readFileSync(join(root, LISTING_FILE), 'utf8'))
    result.relisted = relist(listedFromRepository(listing, names), result.plan.next)
  }
  report(result)
}

if (process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error) => {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
    process.exit(1)
  })
}
