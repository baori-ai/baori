const calendars = {
  ann: [
    { id: 'ann-1', summary: 'Ann: supplier call', start: { dateTime: '2026-11-16T09:00:00Z' } },
  ],
  bob: [
    { id: 'bob-1', summary: 'Bob: stock count', start: { dateTime: '2026-11-16T10:00:00Z' } },
    { id: 'bob-2', summary: 'Bob: returns review', start: { dateTime: '2026-11-17T14:00:00Z' } },
  ],
}

export default {
  'list-events': (_input, signedIn) => ({ items: calendars[signedIn?.person] ?? [] }),
}
