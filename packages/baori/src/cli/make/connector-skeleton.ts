import { checkConnector, explain } from '@baori/contract'

import { connectorFiles, type Scaffold } from './connector-files.js'

/**
 * The connector skeleton the AI starts from when a connector is missing (I28, AF-D120): the files of
 * make:connector with the vendor's own hosts, env key names and test-key help put into the baori block,
 * checked against the published connector contract before any AI edit.
 */
export interface SkeletonContract extends Scaffold {
  /** The only hosts the connector may reach. The first one becomes the API description's server. */
  readonly hosts?: readonly string[]
  /** The names of the env keys the connection reads. */
  readonly env?: readonly string[]
  /** Where a person gets a test key for this vendor, in one or two plain sentences (AF-D101). */
  readonly test_key_help?: string
}

type Json = Record<string, unknown>

function filled(block: Json, contract: SkeletonContract): Json {
  return {
    ...block,
    ...(contract.hosts !== undefined && { hosts: [...contract.hosts] }),
    ...(contract.env !== undefined && { env: [...contract.env] }),
    ...(contract.test_key_help !== undefined && { test_key_help: contract.test_key_help }),
  }
}

function served(description: Json, host: string | undefined): Json {
  return host === undefined
    ? description
    : { ...description, servers: [{ url: `https://${host}` }] }
}

const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

/**
 * The files of a connector skeleton, by path in its folder. Throws when the filled baori block breaks
 * the connector contract, naming what is wrong, so no skeleton is written that fails the suite.
 */
export function connectorSkeleton(contract: SkeletonContract): Record<string, string> {
  const files = connectorFiles(contract)
  const manifest = JSON.parse(files['package.json'] ?? '{}') as Json
  const block = filled(manifest.baori as Json, contract)
  const checked = checkConnector(block)
  if (!checked.ok)
    throw new Error(
      `The connector skeleton for ${contract.driver} breaks the connector contract: ` +
        `${explain(checked.problems)}. Fix the hosts, env key names or test-key help and make it again.`,
    )
  const description = JSON.parse(files['openapi.json'] ?? '{}') as Json
  return {
    ...files,
    'package.json': json({ ...manifest, baori: block }),
    'openapi.json': json(served(description, contract.hosts?.[0])),
  }
}
