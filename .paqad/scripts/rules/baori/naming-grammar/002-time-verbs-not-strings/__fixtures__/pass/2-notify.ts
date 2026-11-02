export class ComplaintResolved extends Notification {
  via = { slack: '#support' }
  toSlack(c) { return `Resolved in ${c.minutes} minutes` }
}
