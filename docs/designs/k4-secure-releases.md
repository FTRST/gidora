# K4: Safer settings, builds and releases

[Issue 306](https://github.com/occupysaas/gidora/issues/306)

## What was fine already

Actions and images are pinned to exact versions. Workflows have only the rights they need.
A release waits for the maintainer, has no caches that others can write to, and gets
signed proofs. The image has no shell and an account without rights. Cookies are hidden
from scripts and need HTTPS if the site has it. No dependency had a known problem on
2026-12-27.

## What stops a merge, and what only warns

| Check | When | Effect |
| --- | --- | --- |
| New dependency with a known serious problem | Pull request | Stops the merge |
| Known problems in Go code that Gidora calls, and in Go itself | Weekly, changed dependencies on `main`, release | Stops a release |
| Known problems in npm packages | The same | Stops a release: any in the web app, serious ones in tools |
| Mistakes in workflows, found by zizmor | The same, and changed workflows on `main` | Stops a release from medium severity |

**Old problems don't stop pull requests.** One can be published at any time, and then every
contributor would be stuck with something they didn't cause.

## How fast dependencies are updated

Dependabot opens a pull request at once if an update fixes a known problem. The aim is a
release within a week if Gidora is affected. Other updates come monthly, images weekly, and
only after 7 days, because a stolen package is usually found by then. Dependabot can't sign
off its commits, so the check for that leaves them out in pull requests it opened.

## Headers

- `Strict-Transport-Security` for a year, if `GIDORA_URL` has HTTPS. Not for subdomains, which
  may belong to something else.
- `Permissions-Policy` turns off the camera, microphone, location, payments and USB.
- `Cross-Origin-Resource-Policy` stops other sites from loading anything from here.
- `form-action 'self'` in the content policy: forms can't send data elsewhere.

`Cross-Origin-Opener-Policy` is left out. It would break programs that open the page for
[giving permission](../oauth.md) in a small window.

## Containers

In `compose.yaml` Gidora can't write to its own files and has no special rights, and none of
the containers can get more. The database keeps its rights, because its image starts as root and
then changes to its own account.

## Settings

Gidora warns at the start if `GIDORA_URL` has no HTTPS, except on the same computer. It
doesn't refuse, because a protected network may be enough for a trial.

## Not chosen

- A scan of the finished image: it holds only Gidora, certificates and time zones, which the
  checks above and Dependabot cover.
- Rating the repository with OpenSSF Scorecard: useful later, but it finds nothing by itself.
