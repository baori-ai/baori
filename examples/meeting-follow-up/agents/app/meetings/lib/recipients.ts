/** One recipient as Outlook writes it. */
export interface Recipient {
  readonly emailAddress: { readonly address: string }
}

const list = (value: unknown): readonly unknown[] => (Array.isArray(value) ? value : [])

/** The address of one recipient, or none when the value has no text address. */
const addressOf = (one: unknown): string | undefined => {
  const address = (one as { emailAddress?: { address?: unknown } } | null)?.emailAddress?.address
  return typeof address === 'string' ? address : undefined
}

/** The addresses of a send's recipients, or none when the value is not a list. */
export const addressesOf = (recipients: unknown): string[] =>
  list(recipients)
    .map(addressOf)
    .filter((address): address is string => address !== undefined)

/**
 * Whether the send has a recipient and every one of them attended, ignoring case.
 * The draft comes from the AI and is never trusted: a value that is not a list,
 * an empty list or a recipient with no address all fail the check.
 */
export function onlyAttendees(recipients: unknown, attendees: unknown): boolean {
  if (!Array.isArray(recipients) || recipients.length === 0) return false
  const known = list(attendees).map((one) => String(one).toLowerCase())
  return recipients.every((one) => {
    const address = addressOf(one)
    return address !== undefined && known.includes(address.toLowerCase())
  })
}

/** The attendees as the invitation takes them. */
export const inviteesOf = (attendees: unknown): Recipient[] =>
  list(attendees).map((address) => ({ emailAddress: { address: String(address) } }))
