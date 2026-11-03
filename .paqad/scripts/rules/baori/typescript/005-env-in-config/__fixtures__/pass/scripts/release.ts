const tag = process.env.RELEASE_TAG ?? 'next'

export function releaseTag(): string {
  return tag
}

export const dryRun = process.env.DRY_RUN === '1'
