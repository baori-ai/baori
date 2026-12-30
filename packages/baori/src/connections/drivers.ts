import { unknownDriver } from '../errors/config/connections.js'
import { webhookDriver } from '../webhooks/signing.js'

/**
 * A driver as the build knows it: its name, the settings it accepts, the env keys it must have,
 * whether it derives hosts from its settings, which settings are secret and what
 * this.connection() gives on fakes. A secret setting is read through env() only. `address` names
 * the setting that holds a server address, whose host joins the hosts; `described` names the
 * setting that holds an API description file, whose servers the build adds to the hosts.
 */
export interface Driver {
  readonly name: string
  readonly accepts: readonly string[]
  readonly needs: readonly string[]
  readonly hosts: boolean
  readonly secret: (setting: string) => boolean
  readonly fake: 'required' | 'optional'
  readonly address?: string
  /** True when the address must be https on a host off this machine: a hosted model service, as the guard checks it. */
  readonly offMachine?: true
  readonly described?: string
  /** True for the driver of a connector package, whose tools and hosts the package declares. */
  readonly connector?: true
}

const CREDENTIAL = /auth|cookie|token|secret|key|password|signature/iu
const HEADER = 'headers.'

const httpSecret = (setting: string): boolean =>
  setting === 'token' ||
  (setting.startsWith(HEADER) && CREDENTIAL.test(setting.slice(HEADER.length)))

const builtIn: readonly Driver[] = [
  { name: 'fakes', accepts: [], needs: [], hosts: false, secret: () => false, fake: 'required' },
  {
    name: 'http',
    accepts: ['hosts', 'token', 'headers'],
    needs: [],
    hosts: true,
    secret: httpSecret,
    fake: 'optional',
  },
  {
    name: 'mcp',
    accepts: ['url', 'token', 'headers', 'hosts', 'read'],
    needs: [],
    hosts: true,
    secret: httpSecret,
    fake: 'optional',
    address: 'url',
  },
  {
    name: 'openapi',
    accepts: ['spec', 'hosts', 'token', 'headers', 'exclude', 'rename'],
    needs: [],
    hosts: true,
    secret: httpSecret,
    fake: 'optional',
    described: 'spec',
  },
  webhookDriver,
  {
    name: 'agent',
    accepts: ['url', 'environment', 'entries'],
    needs: [],
    hosts: true,
    secret: () => false,
    fake: 'optional',
    address: 'url',
  },
  {
    name: 'otlp',
    accepts: ['url', 'headers', 'hosts'],
    needs: ['url'],
    hosts: true,
    secret: (setting) => setting.startsWith(HEADER),
    fake: 'optional',
    address: 'url',
  },
  {
    name: 'postgres',
    accepts: ['url', 'host', 'port', 'statements'],
    needs: ['url'],
    hosts: false,
    secret: (setting) => setting === 'url',
    fake: 'optional',
  },
  {
    name: 'mysql',
    accepts: ['dsn', 'host', 'port', 'statements'],
    needs: ['dsn'],
    hosts: false,
    secret: (setting) => setting === 'dsn',
    fake: 'optional',
  },
  /** The built-in baori connection the guard serves in-process for Momo and the Brain agents. */
  { name: 'baori', accepts: [], needs: [], hosts: false, secret: () => false, fake: 'optional' },
]

const builtInNames = builtIn.map((driver) => driver.name).sort()

const known = new Map(builtIn.map((d) => [d.name, d]))

/** The drivers the build knows, by name. A driver package registers here, by name only. */
export const drivers: ReadonlyMap<string, Driver> = known

/**
 * Makes the drivers of installed driver packages known, read from their metadata. A package
 * driver never replaces a built-in one of the same name: the postgres package's connections are
 * the built-in postgres connections that declare statements.
 */
export function registerDrivers(added: readonly Driver[]): void {
  for (const driver of added)
    if (!builtInNames.includes(driver.name)) known.set(driver.name, driver)
}

/** The built-in drivers in one phrase, such as "fakes, http, mcp and openapi", for the sentences. */
export function builtInDrivers(): string {
  return `${builtInNames.slice(0, -1).join(', ')} and ${String(builtInNames.at(-1))}`
}

/** The driver of a connection. An unknown name is only text: nothing is installed or imported. */
export function driverOf(file: string, connection: string, name: string): Driver {
  const driver = drivers.get(name)
  if (driver === undefined) throw unknownDriver({ file, connection }, name, builtInDrivers())
  return driver
}
