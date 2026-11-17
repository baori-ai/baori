const PHONE_NUMBER_ID = '106540352242922'
const metadata = { display_phone_number: '15550783881', phone_number_id: PHONE_NUMBER_ID }
const contacts = [{ profile: { name: 'Sheena Nelson' }, wa_id: '16505551234' }]

export const events = {
  'message.received': {
    from: '16505551234',
    id: 'wamid.HBgLMTY1MDU1NTEyMzQVAgASGBQzQTRBNjU5OUFFRTAzODEwMTQ0RgA=',
    timestamp: '1763370000',
    type: 'text',
    text: { body: 'Is my order on its way?' },
    metadata,
    contacts,
  },
  'message.status': {
    id: 'wamid.HBgLMTY1MDU1NTEyMzQVAgARGBI3MDNCMDE3NUQ3MUI4OTEyNkQA',
    status: 'delivered',
    timestamp: '1763370060',
    recipient_id: '16505551234',
    metadata,
    contacts,
  },
}

export const headers = {
  'Content-Type': 'application/json',
}
