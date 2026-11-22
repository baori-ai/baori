import { entry } from 'baori'

import { scheduleBrain } from '@baori/brain'
import Brief from '@baori/brain/app/brain/agents/brief/Brief.js'
import Intake from '@baori/brain/app/brain/agents/intake/Intake.js'
import Watch from '@baori/brain/app/brain/agents/watch/Watch.js'

scheduleBrain(entry, { intake: Intake, watch: Watch, brief: Brief })
