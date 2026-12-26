# Email

Gidora can send notifications and password links through your own mail server.
Without one it works as before.

## Set it up

Start Gidora with these settings. With Docker Compose, put them in a file named
`.env` next to `compose.yaml`, and keep that file private.

```bash
GIDORA_URL=https://gidora.example.com
GIDORA_SMTP_ADDR=smtp.example.com:587
GIDORA_SMTP_FROM="Gidora <gidora@example.com>"
GIDORA_SMTP_USERNAME=...
GIDORA_SMTP_PASSWORD=...
```

- `GIDORA_URL` is needed because emails link to your site.
- Leave out the username and password if the server needs no sign-in. Otherwise
  it must support the PLAIN method. Some providers need a separate app password.
- Port 465 uses TLS from the start. On other ports Gidora switches to TLS and
  sends nothing if the server can't. For a server on a private network without
  TLS, set `GIDORA_SMTP_TLS=off`. A password then only works on the same computer.

Restart Gidora. As an administrator, open **Account → People → Email** and send
yourself a test message. If it fails, the page shows what the server said.

## What it sends

- **Notifications** that nobody has read within a minute, in the language that
  the person last chose in Gidora. If the mail server doesn't work, Gidora keeps
  trying for a day.
- **A daily summary** instead, for people who choose it, at a time they choose. It has
  everything unread of the last day that they can still see, up to 50 events and
  the number of older ones. Without anything to say there is no email.
- **Password links**, when an administrator chooses **Send by email** after adding
  a person or resetting a password.

On their account page, people choose events, also for single projects, and when emails
arrive: at once or once a day, in which time zone, and quiet hours in which nothing is
sent. What waited comes as one summary when the quiet hours end. They can turn off all of
this email there, or with the link in every email, which also stops the summary.
Password links are always sent right away. The demo's made-up people get no email.

The log has the reasons for failed emails. It can contain the mail server's
answer, which may include an address.
