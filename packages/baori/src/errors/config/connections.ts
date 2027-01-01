import { BuildError } from '../BuildError.js'

const CONNECTIONS_FILE = 'config/connections.ts'

export function envOutsideConfig(key: string): BuildError {
  return new BuildError(
    'env-outside-config',
    `env('${key}') is read outside config/. Read the key in ${CONNECTIONS_FILE} and reach the ` +
      'system through this.connection() in the tool.',
  )
}

export function badEnvKey(key: string): BuildError {
  return new BuildError(
    'env-bad-key',
    `The env key '${key}' is not upper case with digits and underscores. Name it like PAYMENTS_KEY.`,
  )
}

export function badConnectionName(file: string, name: string): BuildError {
  return new BuildError(
    'connection-bad-name',
    `${file} names a connection '${name}'. Name it in kebab-case, starting with a letter, like shop.`,
  )
}

interface Place {
  readonly file: string
  readonly connection: string
}

export function unknownDriver(place: Place, driver: string, builtIn: string): BuildError {
  return new BuildError(
    'connection-unknown-driver',
    `Connection ${place.connection} in ${place.file} uses the driver '${driver}', which Baori ` +
      `does not know. A driver is the package @baori/${driver}; the built-in drivers are ` +
      `${builtIn}.`,
  )
}

export function badAddress({ file, connection }: Place, setting: string): BuildError {
  return new BuildError(
    'connection-bad-address',
    `Connection ${connection} in ${file} needs ${setting}, the address of its server, written ` +
      `plainly. Add ${setting}: 'https://mcp.example.com/mcp'; only the key or token is read ` +
      'with env().',
  )
}

export function insecureAddress({ file, connection }: Place, setting: string): BuildError {
  return new BuildError(
    'connection-insecure-address',
    `Connection ${connection} in ${file} has a ${setting} that is not https, so its key would ` +
      'travel in the clear. Use an https address; http is allowed for localhost only.',
  )
}

/** The guard's own words for a hosted model service it does not call, said by the build. */
export function onThisMachine({ file, connection }: Place, address: string): BuildError {
  return badSetting(
    file,
    connection,
    `cannot be used: the model service address "${address}" must be https on a host off this machine, with no user or password in it; a model on this machine is the local driver's`,
  )
}

export function badSetting(file: string, connection: string, problem: string): BuildError {
  return new BuildError('connection-bad-setting', `Connection ${connection} in ${file} ${problem}.`)
}

export function noHosts(file: string, connection: string): BuildError {
  return new BuildError(
    'connection-no-hosts',
    `Connection ${connection} in ${file} states no hosts. ` +
      `Add hosts: ['api.example.com'], the only hosts it may reach.`,
  )
}

export function badHost(file: string, connection: string, host: string): BuildError {
  return new BuildError(
    'connection-bad-host',
    `Connection ${connection} in ${file} lists the host '${host}'. Write a plain host name like ` +
      'api.example.com, with no scheme, path or wildcard.',
  )
}

export function toolsList(file: string, connection: string, tool: string): BuildError {
  return new BuildError(
    'connection-tools-list',
    `Connection ${connection} in ${file} lists tools, which a connection no longer does. Remove ` +
      `tools and add static readonly connection = '${connection}' to the tool ${tool}.`,
  )
}

export function bothForms(): BuildError {
  return new BuildError(
    'connections-both-forms',
    `Both ${CONNECTIONS_FILE} and config/connections/ exist. Keep one: move every connection ` +
      'into the file, or one connection per file into the folder.',
  )
}

export function duplicateConnection(name: string, files: readonly string[]): BuildError {
  return new BuildError(
    'connection-duplicate',
    `Connection ${name} is declared in both ${files.join(' and ')}. Keep one of them.`,
  )
}

export function connectionFileShape(file: string, count: number): BuildError {
  return new BuildError(
    'connection-file-shape',
    `${file} declares ${String(count)} connections. A file in config/connections/ declares ` +
      'exactly one, with one defineConnections call.',
  )
}

export function connectionsOutsideFile(file: string): BuildError {
  return new BuildError(
    'connection-misplaced',
    `${file} calls defineConnections. Connections are declared in ${CONNECTIONS_FILE} or ` +
      'config/connections/ only; move the call there.',
  )
}

export function configFileFailed(file: string, reason: string): BuildError {
  return new BuildError('config-file-failed', `Loading ${file} failed: ${reason}`)
}

export function connectionsInConfig(): BuildError {
  return new BuildError(
    'connections-in-config',
    'baori.config.ts still holds a connections block, which now lives in its own file. Move ' +
      `each connection into ${CONNECTIONS_FILE} with defineConnections, and keep only the ` +
      'namespace and the memory retention in baori.config.ts.',
  )
}

export function envNotIgnored(): BuildError {
  return new BuildError(
    'env-not-ignored',
    'The project .env is not ignored by git, so a secret in it could be committed. Add .env to ' +
      '.gitignore and build again.',
  )
}
