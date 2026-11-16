const contact = { portalId: 12345678, objectId: 501, occurredAt: 1793700000000 }
const deal = { portalId: 12345678, objectId: 9001, occurredAt: 1793700060000 }

export const events = {
  'contact.creation': { eventId: 7001, subscriptionType: 'contact.creation', ...contact },
  'contact.propertyChange': {
    eventId: 7002,
    subscriptionType: 'contact.propertyChange',
    ...contact,
    propertyName: 'lifecyclestage',
    propertyValue: 'lead',
  },
  'deal.creation': { eventId: 7003, subscriptionType: 'deal.creation', ...deal },
  'deal.propertyChange': {
    eventId: 7004,
    subscriptionType: 'deal.propertyChange',
    ...deal,
    propertyName: 'dealstage',
    propertyValue: 'closedwon',
  },
}
