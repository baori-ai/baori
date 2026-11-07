import { entry } from '../../../../src/index.js'
import Alpha from '../app/agents/alpha/Alpha.js'

entry(['webhook:zendesk'], Alpha)
