import { Approval } from 'baori'

interface Moment {
  readonly dateTime: string
  readonly timeZone: string
}

interface Seen {
  readonly draft: { readonly meeting: string }
  readonly slot: { readonly start: Moment; readonly end: Moment }
  readonly input: { readonly attendees: readonly string[] }
}

export class BookMeeting extends Approval {
  readonly key = 'bookMeeting'
  readonly canChange = ['subject', 'start.dateTime', 'end.dateTime']
  readonly changeKinds = {
    subject: 'text',
    'start.dateTime': 'start',
    'end.dateTime': 'end',
  } as const

  show(c: Seen): { subject: string; start: Moment; end: Moment; attendees: readonly string[] } {
    return {
      subject: c.draft.meeting,
      start: c.slot.start,
      end: c.slot.end,
      attendees: c.input.attendees,
    }
  }
}
