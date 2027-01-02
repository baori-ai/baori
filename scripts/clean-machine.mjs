#!/usr/bin/env node
// The clean-machine check of a release: a person with Node 26 only installs the packed tarballs and gets to a finished
// run on fakes. It needs Node's own modules only, so it runs in a container that has no clone.
//   install --tarballs <dir> --work <new folder> [--no-tools go,git] [--drop <package>]
//   walk --work <that folder> [--offline]
// The two halves are apart so that the container's network can be cut between them. --drop leaves one package out of
// the registry, to see the check fail.
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { installAll } from './clean-machine/install.mjs'
import { machineAt, need, refuseTools } from './clean-machine/machine.mjs'
import { serveRelease } from './clean-machine/registry.mjs'
import { refuseNetwork, walk } from './clean-machine/walk.mjs'

const STATE = 'project.json'

const option = (args, name) => {
  const at = args.indexOf(name)
  return at < 0 ? undefined : args[at + 1]
}

const releaseIn = (dir) => {
  const { version, packages } = JSON.parse(readFileSync(join(dir, 'release.json'), 'utf8'))
  return { version, packages: packages.map((one) => ({ ...one, path: join(dir, one.file) })) }
}

/** The install half. The registry answers only what the release holds, so an old version can never stand in. */
const install = async (args) => {
  const work = resolve(option(args, '--work'))
  need(!existsSync(work), `${work} is there already: name a new folder`)
  await refuseTools((option(args, '--no-tools') ?? '').split(',').filter(Boolean))
  const release = releaseIn(resolve(option(args, '--tarballs')))
  const dropped = option(args, '--drop')
  const served = release.packages.filter((one) => one.name !== dropped)
  const registry = await serveRelease(served.map((one) => readFileSync(one.path)))
  try {
    const machine = machineAt({ work, registry: registry.address })
    const project = await installAll(machine, release)
    writeFileSync(join(work, STATE), JSON.stringify(project))
  } finally {
    registry.close()
  }
}

/** The walk half, on both projects the install half made. */
const walkAll = async (args) => {
  const work = resolve(option(args, '--work'))
  if (args.includes('--offline')) await refuseNetwork()
  const machine = machineAt({ work })
  const { app, bare, dev } = JSON.parse(readFileSync(join(work, STATE), 'utf8'))
  await walk(machine, { app, dev })
  await walk(machine, { app: bare, dev })
}

const HALVES = { install, walk: walkAll }

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP'])
    process.once(signal, () => process.exit(130))
  const [half, ...args] = process.argv.slice(2)
  try {
    need(HALVES[half] !== undefined, 'name the half to run: install or walk')
    await HALVES[half](args)
    process.stdout.write(`clean-machine: ${half} passed\n`)
  } catch (error) {
    process.stderr.write(`clean-machine: ${half} failed: ${error.message}\n`)
    process.exitCode = 1
  }
}
