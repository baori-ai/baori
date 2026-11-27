import { Knowledge, source } from 'baori'

/** What the shop wrote down: returns, delivery, sizes, warranty and opening hours. */
export class Policies extends Knowledge {
  override readonly key = 'policies'
  override readonly purpose = 'Answers from what the shop wrote down.'
  override readonly from = ['knowledge/policies', source('drive', 'Policies')]
}
