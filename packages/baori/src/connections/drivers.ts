import { unknownDriver } from '../errors/config/connections.js'

/**
 * A driver as the build knows it: its name, the settings it accepts, the env keys it must have,
 * whether it derives hosts from its settings, which settings are secret and what
 * this.connection() gives on fakes. A secret setting is read through env() only.
 */
export interface Driver {
  readonly name: string
  readonly accepts: readonly string[]
  readonly needs: readonly string[]
  readonly hosts: boolean
  readonly secret: (setting: string) => boolean
  readonly fake: 'required' | 'optional'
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
]

const known = new Map(builtIn.map((d) => [d.name, d]))

/** The drivers the build knows, by name. A driver package registers here, by name only. */
export const drivers: ReadonlyMap<string, Driver> = known

/** Makes the drivers of installed driver packages known, read from their metadata. */
export function registerDrivers(added: readonly Driver[]): void {
  for (const driver of added) known.set(driver.name, driver)
}

/** The driver of a connection. An unknown name is only text: nothing is installed or imported. */
export function driverOf(file: string, connection: string, name: string): Driver {
  const driver = drivers.get(name)
  if (driver === undefined) throw unknownDriver(file, connection, name)
  return driver
}
