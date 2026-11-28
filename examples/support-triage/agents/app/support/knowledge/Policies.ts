import { Knowledge, source } from 'baori'

/** The desk's bookshelf: returns, delivery, sizes, warranty and opening hours, as the shop wrote them. */
export class Policies extends Knowledge {
  override readonly key = 'policies'
  override readonly purpose = 'Answers a ticket from what the shop wrote down.'
  override readonly from = ['knowledge/policies', source('drive', 'Policies')]
}
