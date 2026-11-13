import { entry, Knowledge } from '../../../../src/index.js'

class Policies extends Knowledge {
  override readonly from = 'knowledge/policies'
}

entry.schedule(Policies).daily().at(3).in('Europe/Amsterdam')
