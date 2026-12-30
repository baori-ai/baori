import { entry } from 'baori'

import Solo from '../app/agents/solo/Solo.js'

entry.http('/solo', Solo)
