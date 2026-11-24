// The image half of the setup plan: the immutable ECR repository, the amd64 build and push of the runtime image and
// its offline cosign simple-signing, with the private key kept in the key folder outside the repository.
import { basename, dirname, join } from 'node:path'

import { REPOSITORY, registry, repositoryUri, tagArg } from './names.mjs'
import { aws } from './setup-iam.mjs'

/** Where the signing material sits, every path inside the key folder outside the repository. */
export const keyFiles = ({ keyDir }) => ({
  prefix: join(keyDir, 'cosign'),
  privateKey: join(keyDir, 'cosign.key'),
  publicKey: join(keyDir, 'cosign.pub'),
  payload: join(keyDir, 'payload.json'),
  signature: join(keyDir, 'payload.bundle'),
})

/** The image by digest, once the push is read back. */
export const imageRef = (inputs) => `${repositoryUri(inputs)}@{{digest}}`

export const unless = (state, key, steps) => (state.exists.has(key) ? [] : steps)

export const repositorySteps = (inputs, state) => {
  const create = ['ecr', 'create-repository', '--repository-name', REPOSITORY]
  const immutable = ['--image-tag-mutability', 'IMMUTABLE', '--tags', tagArg]
  return unless(state, 'repository', [
    { resource: `ECR repository ${REPOSITORY}`, argv: aws(inputs, ...create, ...immutable) },
  ])
}

/**
 * With --ca-file, the file's folder becomes the extra-ca build context and its name the EXTRA_CA_FILE build argument:
 * the Dockerfile trusts it in the golang and amazonlinux build stages alone, never in the runtime image.
 */
const caArgs = (inputs) =>
  inputs.caFile === undefined
    ? []
    : [
        '--build-context',
        `extra-ca=${dirname(inputs.caFile)}`,
        '--build-arg',
        `EXTRA_CA_FILE=${basename(inputs.caFile)}`,
      ]

const pushSteps = (inputs) => {
  const tagged = `${repositoryUri(inputs)}:${inputs.imageTag}`
  const build = [
    ...['docker', 'buildx', 'build', '--platform', 'linux/amd64', '--provenance=false'],
    ...caArgs(inputs),
  ]
  const login = ['docker', 'login', '--username', 'AWS', '--password-stdin', registry(inputs)]
  return [
    {
      resource: 'ECR sign-in',
      argv: aws(inputs, 'ecr', 'get-login-password'),
      capture: 'ecrPassword',
      secret: true,
    },
    { resource: 'ECR sign-in', argv: login, stdin: '{{ecrPassword}}' },
    {
      resource: `image ${tagged}`,
      argv: [...build, '--file', 'docker/runtime/Dockerfile', '--tag', tagged, '--push', '.'],
    },
  ]
}

/** Builds and pushes the image unless its tag is there, then reads its digest back. */
export const imageSteps = (inputs, state) => {
  const read = ['ecr', 'describe-images', '--repository-name', REPOSITORY]
  const query = ['--query', 'imageDetails[0].imageDigest', '--output', 'text']
  return [
    ...unless(state, 'image', pushSteps(inputs)),
    {
      resource: `image ${REPOSITORY}:${inputs.imageTag}`,
      argv: aws(inputs, ...read, '--image-ids', `imageTag=${inputs.imageTag}`, ...query),
      capture: 'digest',
    },
  ]
}

/**
 * cosign signs offline: no signing config, no transparency log; the private key never leaves the key folder. It
 * writes a cosign bundle, the one signature format baori ship, baori deploy and imagesig read, and the form cosign
 * 3.1 writes offline without --new-bundle-format=false.
 */
export const signingSteps = (inputs, state) => {
  const files = keyFiles(inputs)
  const offline = ['--use-signing-config=false', '--tlog-upload=false']
  return [
    ...unless(state, 'keypair', [
      {
        resource: 'cosign key pair',
        argv: ['cosign', 'generate-key-pair', '--output-key-prefix', files.prefix],
        interactive: true,
      },
    ]),
    {
      resource: 'signing payload',
      argv: ['cosign', 'generate', imageRef(inputs)],
      stdoutTo: files.payload,
    },
    {
      resource: 'payload signature',
      argv: ['cosign', 'sign-blob', '--yes', '--key', files.privateKey, ...offline].concat([
        '--bundle',
        files.signature,
        files.payload,
      ]),
      interactive: true,
    },
  ]
}
