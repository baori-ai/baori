// The machine a clean-machine check pretends to be: a new home, npm cache and temporary folder outside the repository,
// with Node and npm and nothing of Baori. Every command runs through here and is printed, as a person would type it.
import { spawn } from 'node:child_process'
import { chmodSync, existsSync, mkdirSync, realpathSync, writeFileSync } from 'node:fs'
import { delimiter, join } from 'node:path'
import process from 'node:process'

/** Fails the check with a sentence. */
export const need = (holds, said) => {
  if (!holds) throw new Error(said)
}

const RECORD = 'go-ran'

/** Puts a go first on the PATH that records each call and fails, so a use of it cannot stay hidden. */
const recordingGo = (work) => {
  const folder = join(work, 'decoys')
  mkdirSync(folder, { recursive: true })
  const file = join(folder, 'go')
  writeFileSync(file, `#!/bin/sh\necho "$@" >> '${join(work, RECORD)}'\nexit 1\n`)
  chmodSync(file, 0o755)
  return folder
}

/**
 * The environment of the person: only what a new machine has, the registry the check names, and the CA of a proxy when
 * the check was given one, since npm fetches the public tarballs from npm itself.
 */
const environmentOf = ({ work, registry }) => {
  const ca = process.env.NODE_EXTRA_CA_CERTS
  for (const name of ['home', 'cache', 'tmp']) mkdirSync(join(work, name), { recursive: true })
  return {
    PATH: [recordingGo(work), process.env.PATH].join(delimiter),
    HOME: join(work, 'home'),
    TMPDIR: join(work, 'tmp'),
    npm_config_cache: join(work, 'cache'),
    npm_config_audit: 'false',
    npm_config_fund: 'false',
    npm_config_update_notifier: 'false',
    ...(ca ? { NODE_EXTRA_CA_CERTS: ca } : {}),
    ...(registry === undefined
      ? {}
      : { npm_config_registry: registry, npm_config_replace_registry_host: 'never' }),
  }
}

/** Runs one command to its end and gives its exit code and everything it said. */
const runTo = (command, { cwd, env }) =>
  new Promise((resolve, reject) => {
    process.stdout.write(`$ ${command}\n`)
    const child = spawn('sh', ['-c', command], { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] })
    let said = ''
    for (const stream of [child.stdout, child.stderr])
      stream.on('data', (chunk) => {
        said += chunk
      })
    child.once('error', reject)
    child.once('close', (code) => resolve({ code, said }))
  })

/** The machine at `work`: how to run a command there, one that must pass, and whether go was ever started. */
export const machineAt = ({ work, registry }) => {
  mkdirSync(work, { recursive: true })
  const root = realpathSync(work)
  const env = environmentOf({ work: root, registry })
  const run = (command, cwd = root) => runTo(command, { cwd, env })
  return {
    work: root,
    env,
    run,
    pass: async (command, cwd) => {
      const { code, said } = await run(command, cwd)
      need(code === 0, `${command} exited ${code}:\n${said}`)
      need(
        !said.includes('EBADENGINE'),
        `${command} installed a package that does not support this Node:\n${said}`,
      )
      return said
    },
    goRan: () => existsSync(join(root, RECORD)),
  }
}

/** Fails when the machine has one of these tools, so a pass cannot rest on it. */
export const refuseTools = async (tools) => {
  for (const tool of tools) {
    const { code, said } = await runTo(`command -v ${tool}`, { env: process.env })
    need(code !== 0, `this machine is not clean: ${tool} is at ${said.trim()}`)
  }
}
