import { entry } from 'baori'

import Status from '../app/agents/status/Status.js'

entry.http('/status', Status).public()
