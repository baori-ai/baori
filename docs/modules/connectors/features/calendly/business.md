# Calendly

A business that books meetings through Calendly can let an agent see who the token belongs to, list the meetings booked with a person or the whole organization in a time range, read one meeting and its invitees with their answers to the booking questions, cancel a meeting with a reason, and make a single-use booking link for one event type. Each write waits for a person to approve the exact meeting or event type shown to them.

- **Signing in.** The connection holds a personal access token, read from `CALENDLY_API_TOKEN`. Every call goes to `api.calendly.com` and no other host.
- **Permissions.** Calendly tokens now carry scopes, chosen when the token is made. The package names Calendly's own: `users:read`, `scheduled_events:read`, `scheduled_events:write` and `scheduling_links:write`, one per tool, so a grant can give an agent the reads without the cancel or the links. An organization admin's token reaches every member's meetings.
- **Cancelling.** A cancel ends the meeting for everyone on it and cannot be undone; it always carries the reason given. A second cancel of the same meeting is refused by Calendly, so a cancel never happens twice.
- **Links.** A single-use link lets one invitee book one meeting of that type. Making it books nothing.
- **Events.** A booking (`invitee.created`) and a cancellation (`invitee.canceled`) can each start an agent, signed by Calendly with the webhook's signing key.
- **Untrusted text.** Names, booking answers, notes and cancel reasons are written by people: they never add a tool or start a write.
- **Personal data.** Invitee names, emails, phone numbers for reminders and answers are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the writes included, so an agent plays with no key.

Not in this package: booking an invitee, no-shows, event type and availability changes, data deletion and webhook subscription management.
