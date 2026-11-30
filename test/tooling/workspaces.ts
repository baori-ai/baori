/** Every workspace of the root package.json, in its order. */
export const workspaces = [
  'packages/contract',
  'packages/signer',
  'packages/mcp',
  'packages/baori',
  'packages/create-baori',
  ...'airtable calendly confluence email github gohighlevel google-drive google-workspace hubspot intercom jira linear mailchimp microsoft-365 mollie mysql notion perspective postgres s3 sharepoint shopify slack stripe teams telegram twilio whatsapp woocommerce zendesk'
    .split(' ')
    .map((name) => `packages/connector-${name}`),
  'packages/memory-postgres',
  'packages/knowledge-postgres',
  'packages/model-anthropic',
  'packages/model-compatible',
  'packages/model-local',
  'packages/model-openai',
  'packages/tokens',
  'packages/stream-client',
  'packages/view',
  'packages/brain',
  ...[
    'acme-shop',
    'lead-follow-up',
    'meeting-follow-up',
    'support-triage',
    'ask-the-handbook',
    'pilot-brain',
  ].map((name) => `examples/${name}/agents`),
]
