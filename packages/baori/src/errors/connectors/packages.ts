import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

export function connectorBlockBad(name: string, why: string): BuildError {
  return new BuildError(
    'connector-package-bad',
    `The connector package ${name} cannot be used: the baori block of its package.json is not ` +
      `what a connector declares: ${why}. Install a version of the package that passes the ` +
      'connector suite, or ask its author.',
  )
}

export function packageOperationUnknown(named: {
  name: string
  tool: string
  operation: string
  known: readonly string[]
}): BuildError {
  const { name, tool, operation, known } = named
  return new BuildError(
    'connector-package-operation',
    `The connector package ${name} cannot be used: its tool ${tool} names the operation ` +
      `${visible(operation)}, which its API description does not hold. It holds: ` +
      `${known.map(visible).join(', ') || 'none'}. Install a version of the package that passes ` +
      'the connector suite, or ask its author.',
  )
}

export function packageReadWrites(name: string, tool: string, method: string): BuildError {
  return new BuildError(
    'connector-package-read',
    `The connector package ${name} cannot be used: it declares its tool ${tool} as a read, but ` +
      `the operation is a ${method}, and only GET and HEAD read. Install a version of the ` +
      'package that passes the connector suite, or ask its author.',
  )
}

export function fakeMissing(name: string, tool: string): BuildError {
  return new BuildError(
    'connector-fake-missing',
    `The connector package ${name} cannot answer ${tool} on fakes: its fake has no answer for ` +
      'that tool. Install a version of the package that passes the connector suite, or ask its ' +
      'author.',
  )
}

export function farSideFailed(tool: string, word: unknown): BuildError {
  return new BuildError(
    'connector-far-side-failed',
    `${tool} failed: the far side answered that it did not do it, in its own word, which is ` +
      `not trusted: ${visible(word)}. Nothing was done.`,
  )
}

export function makeBadName(what: 'name' | 'scope', given: string): BuildError {
  const rule =
    what === 'name'
      ? 'A connector name is in kebab-case, starts with a letter and has 2 to 50 characters, ' +
        'like help-desk: it becomes the package name and the driver id.'
      : 'A scope holds lower-case letters, digits, dots, hyphens and underscores, like acme.'
  return new BuildError(
    'connector-make-bad-name',
    `${visible(given)} cannot be the ${what} of a connector package. ${rule} Nothing was ` +
      'written. Run baori make:connector <name> [--scope <scope>].',
  )
}

export function makeFolderTaken(folder: string): BuildError {
  return new BuildError(
    'connector-make-exists',
    `The folder ${folder} is already here, and baori make:connector never writes over one. ` +
      'Nothing was written. Pick another name, or remove the folder first.',
  )
}
