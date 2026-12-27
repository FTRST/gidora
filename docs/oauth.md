# Connect a program to Gidora

In People, open **OAuth programs** as a server administrator. Add the name,
a description, the full return addresses and the permissions the program
may request. Use HTTPS. A native program can use HTTP on 127.0.0.1 or
[::1] with a port chosen when it starts. Keep the path and query identical.

Choose confidential only for a program that can protect a secret on a
server. Copy its secret when shown. Renewing it stops the old secret
immediately. Editing, disabling or deleting the registration ends all
access. A person can also revoke access from Account.

## Ask for access

These examples use a public program and made-up values. Read the endpoints
from the expected server and check its issuer.

```sh
site=https://tracker.example.org
client=example-program
back=https://reports.example.org/back
curl "$site/.well-known/oauth-authorization-server"
```

Generate a fresh random verifier and state for each attempt and keep both
in the initiating session. Use between 43 and 128 unreserved characters for
the verifier. The challenge is its SHA-256 digest in unpadded base64url.
Open the following address in the person's browser, substituting the
program ID, challenge and state. Encode each query value separately.

```text
https://tracker.example.org/oauth/authorize?client_id=example-program&response_type=code&redirect_uri=https%3A%2F%2Freports.example.org%2Fback&scope=read%3Ajira-work%20offline_access&state=EXAMPLE_STATE&code_challenge_method=S256&code_challenge=EXAMPLE_CHALLENGE
```

Check the returned state and iss against the saved state and expected
issuer. Stop on error. Exchange the code once within one minute. For a
confidential program, add HTTP Basic authentication with its client ID
and secret to each token and revocation request.

```sh
curl "$site/oauth/token" -d grant_type=authorization_code \
  -d client_id="$client" --data-urlencode redirect_uri="$back" \
  -d code=EXAMPLE_CODE -d code_verifier=EXAMPLE_VERIFIER

curl -H 'Authorization: Bearer EXAMPLE_ACCESS_TOKEN' "$site/rest/api/3/issue/DEMO-1"

curl "$site/oauth/token" -d grant_type=refresh_token \
  -d client_id="$client" -d refresh_token=EXAMPLE_REFRESH_TOKEN

curl "$site/oauth/revoke" -d client_id="$client" -d token=EXAMPLE_NEW_REFRESH_TOKEN
```

Access lasts an hour. Request offline_access for a refresh token. Save the
new refresh token atomically and serialize renewals. If the reply is lost,
start authorization again. Reusing a spent code or an old refresh token
can revoke the entire grant. Revoking either token ends the grant too.
After 90 idle days the person must authorize again.

## Choose permissions

Ask for the smallest set that works. Read and write are separate.
The person must still have permission for each operation.

| Scope | Use |
| --- | --- |
| read:jira-work | Read issues, files, boards, filters and reports |
| write:jira-work | Change work, including deleting issues or files |
| read:jira-user | Look up people and groups, including the current user |
| manage:jira-project | Change projects, versions and components |
| manage:jira-configuration | Manage configuration, permissions and project creation or deletion |
| manage:jira-webhook | Manage webhooks, including delivery to other sites |
| send:gidora-development | [Send commits, builds and deployments](development.md), and read or delete what this program sent |
| offline_access | Renew access without another browser visit |

See the [operation table](../internal/auth/oauth_scopes.go) for exact
requirements. A closed operation cannot use a program's delegated identity.
