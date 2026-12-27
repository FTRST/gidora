# H3. Programs acting for people

## Why

A program should be able to read issues without holding someone's password
or a token that can change them. The person needs a way to stop it.

## Decisions

Only administrators with a session register up to 100 programs. Public
programs cannot hide a secret. Confidential ones get a random one once,
also on renewal. Keep hashes of all credentials. Editing registration or
deleting it ends grants, so a new destination cannot inherit consent.
Renewing just the secret leaves grants alone.

Use the code flow only. Require S256 even with a secret to bind the exchange
to the requesting instance. Compare registered HTTPS addresses byte for
byte except that HTTP loopback IP literals may vary their port. Reject
ambiguous browser addresses. Before validation show errors locally.
Afterwards append the answer, state and issuer. Keep CORS unchanged.

The app posts the original query under normal session and origin checks.
Use the existing sign-in return path and frame policy. Bind the choice to
the displayed registration revision and viewer. Only confidential programs
can skip a prompt for a subset. Keep one grant per person and program,
at most 50 per person. Lock the person before the program then the grant,
outside project locks. Each code lasts one minute and carries its own
scopes, callback and challenge. Access lasts one hour. Rotate refresh
tokens only for offline_access. Keep spent hashes until grant expiry.
Reject duplicate refreshes within ten seconds without revoking the winner.
A lost reply needs fresh authorization. Later reuse or code replay ends
the grant. Cap live credentials per grant and expire after 90 idle days.
Don't limit failed exchanges: every credential is 256 random bits, so guessing
is hopeless, and a limit would let anyone lock a program out.

Check an explicit route table at authentication. Use classic scopes from
the contract where available. Close account settings, identity management,
audit, import, live streams and unknown routes. Files use work scopes.
Check current rights as usual. Keep audit attribution to the person since
the log has no client field. API tokens currently use Basic. Accept them
also by Bearer prefix, separate from delegated tokens.

## What changes

Add registration, grants and consent to the contract and app. Add discovery,
exchange and revocation to auth. Sweep expired rows with audit retention.

## Tests

Exercise registration, bad addresses, scope coverage, replay, private
projects and withdrawal. Check consent and account pages at phone width.

## Left for later

Dynamic registration, other flows and identifying a program in audit entries.
