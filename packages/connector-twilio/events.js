const ACCOUNT = 'AC0123456789abcdef0123456789abcdef'

export const events = {
  'message.received': {
    MessageSid: 'SM1342fe1b2c904d1ab04f0fc7a58abca9',
    SmsSid: 'SM1342fe1b2c904d1ab04f0fc7a58abca9',
    AccountSid: ACCOUNT,
    From: '+14017122661',
    To: '+15558675310',
    Body: 'Is my order on its way?',
    NumMedia: '0',
    NumSegments: '1',
  },
  'message.status': {
    MessageSid: 'SMded05904ccb347238880ca9264e8fe1c',
    SmsSid: 'SMded05904ccb347238880ca9264e8fe1c',
    AccountSid: ACCOUNT,
    From: '+15558675310',
    To: '+14017122661',
    MessageStatus: 'delivered',
    SmsStatus: 'delivered',
  },
}

export const headers = {
  'Content-Type': 'application/x-www-form-urlencoded',
  'I-Twilio-Idempotency-Token': '6a1f4d5e-2b3c-4d5e-8f90-a1b2c3d4e5f6',
}
