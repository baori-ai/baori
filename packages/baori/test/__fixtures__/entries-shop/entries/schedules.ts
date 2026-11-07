import { entry } from '../../../../src/index.js'
import Beta from '../app/agents/beta/Beta.js'

entry.schedule(Beta).daily().at(6).in('Europe/Amsterdam')
