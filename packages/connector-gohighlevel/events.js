const location = 'exampleLocation01'

const event = (type, webhookId, id) => ({ type, locationId: location, id, webhookId })

export const events = {
  ContactCreate: event('ContactCreate', 'wh-example-1', 'exampleContact501'),
  ContactUpdate: event('ContactUpdate', 'wh-example-2', 'exampleContact501'),
  ContactTagUpdate: event('ContactTagUpdate', 'wh-example-3', 'exampleContact501'),
  NoteCreate: event('NoteCreate', 'wh-example-4', 'exampleNote901'),
  OpportunityCreate: event('OpportunityCreate', 'wh-example-5', 'exampleOpportunity801'),
  OpportunityStageUpdate: event('OpportunityStageUpdate', 'wh-example-6', 'exampleOpportunity801'),
  OpportunityStatusUpdate: event(
    'OpportunityStatusUpdate',
    'wh-example-7',
    'exampleOpportunity801',
  ),
}
