# Single sign-on

Gidora can use one identity provider that speaks OpenID Connect. Passwords keep
working next to it until you [turn them off](#turn-passwords-off).

- **People need an account in Gidora first.** An administrator adds them in
  People, with the email address the provider has for them. Or
  [let a whole domain in](#give-accounts-to-a-domain).
- **The first sign-in links the two**, if the provider says the address is
  verified. After that only the link counts, so a changed address is no problem.
- **Signing out** ends the session in Gidora, not the one at the provider.

> [!WARNING]
> Gidora believes the provider about verified addresses. If it marks an address
> as verified without checking it, someone can enter an administrator's address
> there and get their account here. Some providers let administrators mark any
> address as verified, or do so for everyone coming from another directory.
> Check this before you connect one, especially if people can sign up themselves.

## Give accounts to a domain

In **People → Sign-in settings**, an administrator can list email domains such as
`example.com`. Someone with a verified address there then gets an account the
first time they sign in. It is a standard account without a project role, so
they see nothing until someone adds them to a project. Subdomains must be listed
separately. People who were deactivated stay out.

Taking a domain off the list doesn't change the accounts that exist. Gidora
doesn't notice when someone leaves your organization: deactivate them in People,
which also ends their sessions and API tokens.

## Turn passwords off

On the same page. You must have signed in through the provider yourself, which
shows that it works. Sessions that began with a password end at once, and open
password links stop working. API tokens keep working.

If the provider fails later, whoever runs the server can turn passwords back on:

```bash
gidora allow-passwords                               # without a container
docker compose run --rm gidora allow-passwords       # with Docker Compose
```

People's old passwords work again. If no administrator has one, add one with
`gidora add-user -admin`.

## Take groups from the provider

On the same page, an administrator can say which group at the provider fills which
group in Gidora. One can fill several, and several can fill one. Names must match
exactly, including capital letters. Each time someone signs in through the provider,
they join and leave these groups. Nobody can change by hand who is in them.
Members who were there before stay until they next sign in.

The provider must send the groups in the ID token, as a list of texts or one text.
Gidora reads the claim `groups`. Two more settings help if yours differs:

```bash
GIDORA_OIDC_GROUPS_CLAIM=teams    # the claim's name
GIDORA_OIDC_SCOPES="groups"       # more scopes to ask for, separated by spaces
```

If the claim is missing, or is something else, groups stay as they are and the log
says `OpenID groups were not updated`. Check that your provider sends an **empty list**
for someone without groups. If it leaves the claim out, they keep the groups they had.

You can also list groups whose members are **server administrators**. From then on
each sign-in through the provider gives or takes these rights, even if someone got
them by hand. The last active administrator who can sign in keeps them.

> [!IMPORTANT]
> Gidora notices a change at the provider only when the person signs in again. While
> you use groups, sessions from the provider therefore end after 12 hours. Sessions that
> began with a password last longer, and API tokens keep working with the groups the person
> had. If someone must lose access now, deactivate the account in People. That ends
> their sessions and API tokens at once.

If you connect another provider, check the entries first: its groups may have the
same names and other members.

## Set up zeroauthy

CI checks this with [zeroauthy](https://github.com/occupysaas/zeroauthy) 1.0.0.

1. In its console, open your tenant and create an application of the type
   **Regular web app**.
2. In its settings, add your Gidora's address followed by
   `/rest/gidora/1/oidc/callback` to **Allowed callback URLs**, such as
   `https://gidora.example.com/rest/gidora/1/oidc/callback`.
3. Under **Connections**, turn on the ones people may sign in with.
4. Start Gidora with these settings. The client ID and secret are in the
   application's settings.

   ```bash
   GIDORA_URL=https://gidora.example.com
   GIDORA_OIDC_ISSUER=https://login.example.com/
   GIDORA_OIDC_CLIENT_ID=...
   GIDORA_OIDC_CLIENT_SECRET=...
   GIDORA_OIDC_NAME="Example Inc."
   ```

   The issuer is the tenant's domain and **ends with a slash**.
   `GIDORA_OIDC_NAME` is for the button, “Sign in with Example Inc.”

With Docker Compose, put the settings in a file named `.env` next to
`compose.yaml`. Keep that file private: it has the secret.

## Other providers

Others should work but aren't tested. They need:

- OpenID Connect Discovery, at the issuer plus `/.well-known/openid-configuration`.
- The authorization code flow with PKCE (S256), and the callback address above.
- ID tokens signed with an RSA, ECDSA or Ed25519 key, not with the client secret.
- The claims `email` and `email_verified` in the ID token, the second as `true`
  and not as text. Without them nobody can link their account.
- HTTPS, except on the same computer.

`GIDORA_OIDC_ISSUER` must be exactly the `issuer` in the discovery document,
including a slash at the end or its absence. Leave `GIDORA_OIDC_CLIENT_SECRET`
empty if the provider treats Gidora as a public client.

## A provider with its own certificate authority

Gidora trusts the certificate authorities of its system. If your provider's
certificate comes from another one, add that authority. There is no setting to
skip the check.

- **Docker Compose:** the image reads every file in `/etc/ssl/certs`. Save the
  authority's certificate as `provider-ca.pem`, readable by everyone, and create
  `compose.override.yaml` next to `compose.yaml`:

  ```yaml
  services:
    gidora:
      volumes: ["./provider-ca.pem:/etc/ssl/certs/provider-ca.pem:ro"]
  ```

- **Without a container, on Linux:** add it to the system's authorities, or
  start Gidora with `SSL_CERT_FILE=/path/to/provider-ca.pem`, which it then reads
  instead of the system's usual file.

Restart Gidora afterwards.

## If it doesn't work

The sign-in page says what went wrong in general. Gidora's log has the reason,
after `OpenID sign-in failed`.

| Reason | Check |
| --- | --- |
| `discovery` | Can Gidora's computer or container reach the issuer, and does it trust the certificate? Is the issuer exactly right? In a container, `localhost` is the container itself |
| `authorization` | The provider refused, or the person cancelled |
| `code exchange` | The client secret and the callback address |
| `ID token` | The issuer, the client ID, and the clocks of both computers |
| `unverified` | The address isn't verified at the provider |
| `no-account` | Nobody in Gidora has this address, or that account is already linked to someone else |
| `missing cookie` or `unknown or expired attempt` | People must open Gidora at the address in `GIDORA_URL`, and finish within ten minutes |
