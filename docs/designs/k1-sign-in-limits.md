# K1: Slow down repeated sign-in attempts

[Issue 303](https://github.com/occupysaas/gidora/issues/303) · [Guide](../sign-in-limits.md)

## Why

Nothing stopped a program from trying passwords all day. Each try also costs the
server 19 MiB and some milliseconds for the password hash.

## Decisions

**Counts are in PostgreSQL**, in `sign_in_attempts`, so all servers share them and no
other service is needed. The table is unlogged: writes are cheap, and losing it in a
crash only forgets some attempts. Its keys are hashes, because people type passwords
into the wrong field.

**A try counts before the password is checked** and is taken back if it was right.
Checking first would let many requests at once slip through.

| Counted by | Wrong passwords in 15 minutes |
| --- | --- |
| Account and network address | 10 |
| Network address, all accounts | 100 |
| Account, all addresses | 100 |
| Account in a known browser, in place of the others | 10 |
| Account, when someone signed in enters their password again | 10 |

The 15 minutes start with the first wrong password and never get longer. Beyond the limit
the answer is 429 with `Retry-After`, also for the right password. An unknown address gets
the same answers as an account. An address that is full doesn't add to the account's count.

**Known browsers keep strangers from locking someone out.** Signing in with a password
leaves the cookie `gidora_known`, which opens nothing. Tries in that browser
have their own count, whatever others do. It lasts a year, for the 50 latest
browsers of an account. Someone in a new browser during an attack can use a link to set a password,
which makes the browser known, or a sign-in provider.

**Tokens and links are only counted when they are wrong**: 100 in 15 minutes for each
address. They have at least 130 random bits, so nobody guesses them, and one that works
always does. The limit covers API tokens, SCIM tokens, links to set a password and the secrets
of programs. Expired OAuth access tokens still get 401, because that tells a program
to renew them. Sessions that ended aren't counted either.

**The real address** comes from `X-Forwarded-For` only if the request comes from a
network in `GIDORA_PROXIES`. It is read from the end, up to the first address that isn't
such a proxy, because anyone can put something at the start. With IPv6 the /64 counts,
since one customer usually has all of it. If the header arrives from a private address
that isn't listed, everyone would share the proxy's address. So then only the limits
for accounts apply, and the server's log says once what to set. The standard `Forwarded`
header isn't read: common proxies send the other one.

**The administration log** gets one entry when a limit is reached, not one for each try,
with the account, if there is one, and the network address. It never holds what
someone typed. Entries expire with the rest of the log.

## Not chosen

- Locking the account until an administrator opens it: anyone could lock out anyone.
- Waiting longer after each try: it holds connections open, or needs the same counts.
- Counts in memory: with three servers there would be three times the tries.
- A picture puzzle: it shuts people out and needs another service.

## Limits

- An office behind one address shares its 100 wrong passwords. Known browsers don't.
- Someone with many addresses can keep new browsers out of an account for as long as they go on.
- Signing in through a provider is the provider's to limit.
