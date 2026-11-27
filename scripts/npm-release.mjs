#!/usr/bin/env node
// Publishes every public workspace package under packages/ whose version is not on the registry yet, in
// dependency order, with provenance. It runs from the npm-release workflow's publish job on a v<version> tag,
// after the verify job passed. Authentication is the GitHub OIDC trusted publisher: no token is stored or read.
// With --dry-run, as every CI build runs it, it packs every public package through npm's publish dry run and
// sends nothing to the registry.
import process from 'node:process'
import { resolve } from 'node:path'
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

/** Runs npm's publish dry run for every package, in dependency order, so packaging is proven on every build. */
export const dryRun = ({ root, io = realIo(root) }) => {
  const packages = readPackages(root)
  const priv = packages.filter((one) => one.manifest.private === true)
  if (priv.length > 0) {
    throw new Error(
      `${priv.map((one) => one.manifest.name).join(', ')} is still private: remove "private": true from each package.json so it can be published.`,
    )
  }
  const packed = []
  for (const one of dependencyOrder(packages)) {
    io.dryRun(one.dir)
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
