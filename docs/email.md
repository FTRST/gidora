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
- **Password links**, when an administrator chooses **Send by email** after adding
  a person or resetting a password.

People can choose events or turn off notifications by email on their account page, or with the
link in every email. The demo's made-up people get no email.

The log has the reasons for failed emails. It can contain the mail server's
answer, which may include an address.
