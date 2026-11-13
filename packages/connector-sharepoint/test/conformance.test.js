import { join } from 'node:path'

import { connectorSuite } from 'baori/connector'

connectorSuite(join(import.meta.dirname, '..'))
