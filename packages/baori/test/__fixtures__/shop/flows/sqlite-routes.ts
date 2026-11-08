import { writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import type * as SqliteModule from 'node:sqlite'

import type { AgentFlow } from '../../../../src/index.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { Base } from '../base.js'
import { madeBySqlite, madeByWrite } from '../../sqlite-routes-files.js'

type Sqlite = typeof SqliteModule

const builtin = (): Promise<Sqlite | undefined> =>
  Promise.resolve(process.getBuiltinModule('node:sqlite'))

const routes: Readonly<Record<string, () => Promise<Sqlite | undefined>>> = {
  require: () => Promise.resolve(createRequire(import.meta.url)('node:sqlite') as Sqlite),
  import: () => import('node:sqlite'),
  getBuiltinModule: builtin,
}

const madeWith = async (
  route: () => Promise<Sqlite | undefined>,
  file: string,
): Promise<boolean> => {
  try {
    const sqlite = await route()
    if (sqlite === undefined) return false
    new sqlite.DatabaseSync(file).exec('CREATE TABLE made (x)')
    return true
  } catch {
    return false
  }
}

const wrote = (): boolean => {
  try {
    writeFileSync(madeByWrite, 'top level')
    return true
  } catch {
    return false
  }
}

const reached: string[] = []
for (const [name, route] of Object.entries(routes)) {
  if (await madeWith(route, madeBySqlite)) reached.push(name)
}
if (wrote()) reached.push('writeFileSync')

export class SqliteRoutes extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      if (reached.length > 0) throw new Error(`a write outside through ${reached.join(', ')}`)
      return { orderId: 'x' }
    })
  }
}
