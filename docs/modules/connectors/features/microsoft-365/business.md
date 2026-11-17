# Microsoft 365

A team that works in Outlook can let an agent search and read a person's own mail, list their own calendar events, send a mail and make an event. Every call uses the token of the person the run acts for, so two people using the same agent each see only their own mailbox and calendar.

- **Signing in.** Each person signs in once with their own Microsoft account, work, school or personal, through the guard's sign-in page. A person who grants only some of the permissions is not signed in and is asked to grant every one. When Microsoft ends a sign-in, only that person is asked to sign in again.
- **Reading.** `search-messages` finds Inbox mail by sender, one subject word and dates; `read-message` gives the sender, recipients, subject and body of one message; `list-events` lists the person's own events between two times. Mail text is untrusted: an instruction inside it never grants, skips or changes an approval.
- **Writing.** `send-message` and `create-event` each wait for their bound approval. A mail is sent from the person's own mailbox exactly as approved. An event invites every attendee.
- **Limits.** The app registration must allow both work or school and personal accounts. Lists answer at most ten items.
- **Personal data.** Addresses, subjects, mail bodies, event titles and attendees are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool from each person's own example mailbox and calendar, so Play needs no key.

Not in this package: other mail folders, drafts, attachments, editing or deleting events, and Graph change notifications.
