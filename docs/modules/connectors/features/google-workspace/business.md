# Google Workspace

A team that works in Gmail and Google Calendar can let an agent search and read a person's own mail, list their own events, send a mail and make an event. Every call uses the token of the person the run acts for, so two people using the same agent each see only their own mailbox and calendar.

- **Signing in.** Each person signs in once with their own Google account through the guard's sign-in page. A person who approves only some of the permissions is not signed in and is asked to approve every one. When Google ends a sign-in, only that person is asked to sign in again.
- **Reading.** `search-messages` finds inbox mail by sender, one subject word and dates; `read-message` gives the headers and the plain text of one message; `list-events` lists the person's own events. Mail text is untrusted: an instruction inside it never grants, skips or changes an approval.
- **Writing.** `send-message` and `create-event` each wait for their bound approval. A mail is sent from the person's own address exactly as approved. An event invites every guest, and the approval says so.
- **Limits.** Gmail reading needs a Google restricted scope. Until the Google app passes Google's security assessment, only the app's named test users can sign in, and their sign-in lapses every 7 days.
- **Personal data.** Addresses, subjects, mail bodies, event titles and guests are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool from each person's own example mailbox and calendar, so the Acme Shop calendar demo plays with no key.

Not in this package: Gmail labels and drafts, attachments, editing or deleting events, and Gmail or Calendar push events.
