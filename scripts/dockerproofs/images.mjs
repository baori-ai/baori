// How dockerproofs.mjs builds its images: a plain docker build, or buildx with the proxy CA when --ca-file or
// BAORI_DOCKER_EXTRA_CA is given.
import { statSync } from 'node:fs'
import { basename, dirname, resolve } from 'node:path'
import process from 'node:process'

import { extraCaFlags } from '../docker-extra-ca.mjs'

// imageBuild is the docker command that builds one image; with a CA file it is buildx, which takes --build-context.
export const imageBuild = (file, tag, ca) => [
  ...(ca.length > 0 ? ['buildx', 'build', '--load'] : ['build']),
  '-q',
  ...ca,
  '-f',
  file,
  '-t',
  tag,
  '.',
]

// caArgs reads --ca-file and returns the build context and build argument that pass it to the Dockerfiles.
export const caArgs = (args) => {
  const at = args.indexOf('--ca-file')
  if (at < 0) return []
  const file = resolve(args[at + 1] ?? '')
  if (!statSync(file, { throwIfNoEntry: false })?.isFile())
    throw new Error(`--ca-file ${file} is not a file; give the PEM file of the proxy's CA`)
  return [
    '--build-context',
    `extra-ca=${dirname(file)}`,
    '--build-arg',
    `EXTRA_CA_FILE=${basename(file)}`,
  ]
}

// proofCa is the CA flags of the proofs' image builds: --ca-file when given, else BAORI_DOCKER_EXTRA_CA, which the
// checks runner passes, else none.
export const proofCa = (args, env = process.env) => {
  const given = caArgs(args)
  return given.length > 0 ? given : extraCaFlags(env)
}
