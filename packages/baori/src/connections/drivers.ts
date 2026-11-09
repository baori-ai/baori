import { unknownDriver } from '../errors/config/connections.js'

/**
 * A driver as the build knows it: its name, the settings it accepts, the env keys it must have,
 * whether it derives hosts from its settings, and what this.connection() gives on fakes.
 */
export interface Driver {
  readonly name: string
  readonly accepts: readonly string[]
  readonly needs: readonly string[]
  readonly hosts: boolean
  readonly fake: 'required' | 'optional'
}

const builtIn: readonly Driver[] = [
  { name: 'fakes', accepts: [], needs: [], hosts: false, fake: 'required' },
  {
    name: 'http',
    accepts: ['hosts', 'token', 'headers'],
    needs: [],
    hosts: true,
    fake: 'optional',
  },
]

/** The drivers the build knows, by name. A driver package registers here, by name only. */
export const drivers: ReadonlyMap<string, Driver> = new Map(builtIn.map((d) => [d.name, d]))

/** The driver of a connection. An unknown name is only text: nothing is installed or imported. */
export function driverOf(file: string, connection: string, name: string): Driver {
  const driver = drivers.get(name)
  if (driver === undefined) throw unknownDriver(file, connection, name)
  return driver
}
