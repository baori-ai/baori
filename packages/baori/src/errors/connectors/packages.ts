import { BuildError } from '../BuildError.js'

export function connectorBlockBad(name: string, why: string): BuildError {
  return new BuildError(
    'connector-package-bad',
    `The connector package ${name} cannot be used: the baori block of its package.json is not ` +
      `what a connector declares: ${why}. Install a version of the package that passes the ` +
      'connector suite, or ask its author.',
  )
}
