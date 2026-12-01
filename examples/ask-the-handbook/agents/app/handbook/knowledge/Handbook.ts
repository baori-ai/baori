import { Knowledge, source } from 'baori'

/** The handbook: the leave, expenses and office documents of one SharePoint library, read as .md and .txt. */
export class Handbook extends Knowledge {
  override readonly key = 'handbook'
  override readonly purpose = 'Answers a staff question from what the team wrote down.'
  override readonly from = [source('sharepoint', 'drive-policies')]
}
