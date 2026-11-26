/** The variables the common CI systems set; a person's own machine sets none of them. */
const ciVariables = [
  'CI',
  'GITHUB_ACTIONS',
  'GITLAB_CI',
  'BUILDKITE',
  'CIRCLECI',
  'JENKINS_URL',
  'TF_BUILD',
  'TEAMCITY_VERSION',
  'BITBUCKET_BUILD_NUMBER',
  'DRONE',
  'TRAVIS',
  'CODEBUILD_BUILD_ID',
  'BITRISE_IO',
  'APPVEYOR',
  'SEMAPHORE',
  'BUDDY',
  'CF_BUILD_ID',
  'HARNESS_BUILD_ID',
] as const

/** A variable counts as set when it holds text other than the usual spellings of "off". */
const isSet = (value: string | undefined): boolean => {
  const text = (value ?? '').trim().toLowerCase()
  return text !== '' && text !== 'false' && text !== '0'
}

/** True when the environment says a CI system is running this command. */
export const ciIsSet = (env: Readonly<Record<string, string | undefined>>): boolean =>
  ciVariables.some((name) => isSet(env[name]))
