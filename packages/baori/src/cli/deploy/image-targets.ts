/**
 * One agent image target: the variable naming the customer's own repository, the credential keys env or env:<PREFIX>
 * reads, and the flags the target needs. They are the names runtime/cmd/deploy reads (clouds.go).
 */
export interface ImageTarget {
  readonly base: string
  readonly keys: readonly string[]
  readonly needs: readonly ('account' | 'region')[]
}

/** The AWS keys a credentials reference of env or env:<PREFIX> names. */
export const awsKeys = ['AWS_ACCESS_KEY_ID', 'AWS_SECRET_ACCESS_KEY', 'AWS_SESSION_TOKEN'] as const

const imageTargets: Readonly<Record<string, ImageTarget>> = {
  aws: { base: 'BAORI_AWS_BASE_IMAGE', keys: awsKeys, needs: ['account', 'region'] },
  azure: {
    base: 'BAORI_AZURE_BASE_IMAGE',
    keys: ['AZURE_TENANT_ID', 'AZURE_CLIENT_ID', 'AZURE_CLIENT_SECRET', 'AZURE_SUBSCRIPTION_ID'],
    needs: ['region'],
  },
  gcp: {
    base: 'BAORI_GCP_BASE_IMAGE',
    keys: ['GOOGLE_SERVICE_ACCOUNT_KEY'],
    needs: ['account', 'region'],
  },
  digitalocean: {
    base: 'BAORI_DIGITALOCEAN_BASE_IMAGE',
    keys: ['DIGITALOCEAN_ACCESS_TOKEN'],
    needs: ['region'],
  },
}

/** The agent image target a --target names, or undefined for the server, which runs no agent image. */
export function imageTargetOf(target: string | undefined): ImageTarget | undefined {
  return target !== undefined && Object.hasOwn(imageTargets, target)
    ? imageTargets[target]
    : undefined
}

/** The variable naming the customer's repository for a target; the AWS one when the target runs no agent image. */
export function baseVariableOf(target: string | undefined): string {
  return imageTargetOf(target)?.base ?? 'BAORI_AWS_BASE_IMAGE'
}
