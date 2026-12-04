#!/usr/bin/env node
// Publishes every public workspace package under packages/ whose version is not on the registry yet, in
// dependency order, with provenance. It runs from the npm-release workflow's publish job on a v<version> tag,
// after the verify job passed. Authentication is the GitHub OIDC trusted publisher: no token is stored or read.
// With --dry-run, as every CI build runs it, it packs every public package through npm's publish dry run and
// sends nothing to the registry.
import { execFileSync } from 'node:child_process'
import process from 'node:process'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

import { realIo } from './npm-release/io.mjs'
import { dependencyOrder, readPackages } from './npm-release/order.mjs'

const refuseRepository = ({ tag, verified, io }) => {
  if (verified !== true) {
    throw new Error(
      'the verify job has not passed: run this only from the publish job, which needs the verify job, and pass --verified there.',
    )
  }
  if (!/^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(tag ?? '')) {
    throw new Error(`the tag ${tag ?? '(none)'} is not v<version>: push a tag such as v1.0.0.`)
  }
  if (io.git(['status', '--porcelain']) !== '') {
    throw new Error(
      'the working tree has uncommitted changes: commit or discard them and tag a clean commit.',
    )
  }
  const tagged = io.tagCommit(tag)
  if (tagged === '' || tagged !== io.git(['rev-parse', 'HEAD'])) {
    throw new Error(
      `the tag ${tag} is not at HEAD: check out the tagged commit, or move the tag to the commit you mean to release.`,
    )
  }
}

const refusePackages = (packages, tag) => {
  const priv = packages.filter((one) => one.manifest.private === true)
  if (priv.length > 0) {
    throw new Error(
      `${priv.map((one) => one.manifest.name).join(', ')} is still private: remove "private": true from each package.json before releasing.`,
    )
  }
  const version = tag.slice(1)
  const odd = packages.filter((one) => one.manifest.version !== version)
  if (odd.length > 0) {
    throw new Error(
      `the tag ${tag} does not match the version of ${odd.map((one) => `${one.manifest.name}@${one.manifest.version}`).join(', ')}: set every package to ${version} or tag the version the packages carry.`,
    )
  }
}

/** Throws the first refusal as a sentence that names the fix. Publishes nothing. */
export const refuse = ({ root, tag, verified, io }) => {
  refuseRepository({ tag, verified, io })
  const pins = io.pinProblems?.() ?? []
  if (pins.length > 0) {
    throw new Error(
      `the deploy pins are not ready: ${pins.join('; ')}. Fill them with node scripts/deploy-pin.mjs fill (an owner step), then tag again.`,
    )
  }
  const packages = readPackages(root)
  refusePackages(packages, tag)
  if (!io.lockfileCurrent()) {
    throw new Error(
      'package-lock.json is out of date: run npm install, commit the lockfile and tag again.',
    )
  }
  return packages
}

/**
 * The files npm would pack for the package in dir, from npm's own dry run. Inside a workspace npm answers an object
 * keyed by package name; elsewhere, a list.
 */
const packedFilesOf = (root, dir) => {
  const out = execFileSync('npm', ['pack', '--dry-run', '--json', '--ignore-scripts'], {
    cwd: join(root, dir),
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  const [info] = Object.values(JSON.parse(out))
  return info.files.map((file) => file.path)
}

/** The main and bin targets a package.json names, as paths relative to the package. */
const targetsOf = (manifest) => {
  const bin = typeof manifest.bin === 'string' ? [manifest.bin] : Object.values(manifest.bin ?? {})
  return [manifest.main, ...bin]
    .filter((target) => typeof target === 'string')
    .map((target) => target.replace(/^\.\//, ''))
}

/** Throws a sentence naming each main or bin target the packed files lack, so an unbuilt package never ships. */
const refuseMissingTargets = (manifest, files) => {
  const packed = new Set(files.map((file) => file.replace(/^package\//, '')))
  const missing = targetsOf(manifest).filter((target) => !packed.has(target))
  if (missing.length > 0) {
    throw new Error(
      `${manifest.name}@${manifest.version} would ship without ${missing.join(', ')}: build the package (npm run build) before packing, and list the folder in its files.`,
    )
  }
}

/** Runs npm's publish dry run for every package, in dependency order, so packaging is proven on every build. */
export const dryRun = ({ root, io = realIo(root) }) => {
  const packages = readPackages(root)
  const priv = packages.filter((one) => one.manifest.private === true)
  if (priv.length > 0) {
    throw new Error(
      `${priv.map((one) => one.manifest.name).join(', ')} is still private: remove "private": true from each package.json so it can be published.`,
    )
  }
  const packedFiles = io.packedFiles ?? ((dir) => packedFilesOf(root, dir))
  const packed = []
  for (const one of dependencyOrder(packages)) {
    io.dryRun(one.dir)
    refuseMissingTargets(one.manifest, packedFiles(one.dir))
    packed.push(`${one.manifest.name}@${one.manifest.version}`)
  }
  return { packed }
}

/** Publishes the packages the registry lacks, in dependency order. Returns what it published and skipped. */
export const release = ({ root, tag, verified, io = realIo(root) }) => {
  const packages = refuse({ root, tag, verified, io })
  const published = []
  const skipped = []
  for (const one of dependencyOrder(packages)) {
    const { name, version } = one.manifest
    if (io.isPublished(name, version)) {
      skipped.push(`${name}@${version}`)
      continue
    }
    io.publish(one.dir)
    published.push(`${name}@${version}`)
  }
  return { published, skipped }
}

const option = (args, name) => {
  const at = args.indexOf(name)
  return at < 0 ? undefined : args[at + 1]
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const args = process.argv.slice(2)
  try {
    if (args.includes('--dry-run')) {
      const { packed } = dryRun({ root: resolve(option(args, '--root') ?? '.') })
      process.stdout.write(
        `npm-release: dry run packed ${packed.length} packages, published none\n`,
      )
      process.exit(0)
    }
    const { published, skipped } = release({
      root: resolve(option(args, '--root') ?? '.'),
      tag: option(args, '--tag') ?? process.env.GITHUB_REF_NAME,
      verified: args.includes('--verified'),
    })
    process.stdout.write(
      `npm-release: published ${published.length}, already on the registry ${skipped.length}\n`,
    )
  } catch (error) {
    process.stderr.write(`npm-release: ${error.message}\n`)
    process.exit(1)
  }
}
