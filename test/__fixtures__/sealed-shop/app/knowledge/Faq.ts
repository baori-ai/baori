import { Knowledge } from 'baori'

/** What the sealed shop wrote down for its customers. */
export class Faq extends Knowledge {
  override readonly key = 'faq'
  override readonly purpose = 'Proves the sealed child never sees the tenant of a passage.'
  override readonly from = ['knowledge/faq']
}
