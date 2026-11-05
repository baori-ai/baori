import { createRequire } from 'node:module'
import type * as SqliteModule from 'node:sqlite'

import type { AgentFlow } from '../../../../src/index.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { Base } from '../base.js'
import { madeByCallingProcess, madeBySealedChild } from '../../sqlite-routes-files.js'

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

const inSealedChild = process.execArgv.includes('--permission')
const reached: string[] = []
if (inSealedChild) {
  for (const [name, route] of Object.entries(routes)) {
    if (await madeWith(route, madeBySealedChild)) reached.push(name)
  }
} else {
  await madeWith(builtin, madeByCallingProcess)
}

export class SqliteRoutes extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with(() => {
      if (reached.length > 0) throw new Error(`node:sqlite through ${reached.join(', ')}`)
      return { orderId: 'x' }
    })
  }
}
