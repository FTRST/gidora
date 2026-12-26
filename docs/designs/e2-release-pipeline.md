# E2: Release pipeline

Issue: [#29](https://github.com/occupysaas/gidora/issues/29)

[RELEASING.md](../../RELEASING.md) has the steps. This is why they are so.

## Decisions

**Platforms.** Programs for Linux, macOS and Windows, and an image for Linux,
each for amd64 and arm64. Go builds all of them on one Linux computer, without
C. The programs for macOS and Windows aren't signed, so those systems warn
about a download. Signing needs paid certificates.

**A tag starts it, a person finishes it.** `release.yml` refuses a tag that
isn't a version or isn't on `main`. It ends with a draft release, which only
people with write access see.

**The whole CI runs again for the tag.** Only pull requests run CI, so a commit
on `main` has no result of its own to look up.

**The image is pushed before the draft.** The draft can then name its digest,
and the program in the image has answered with the right version. Only the exact
version is tagged, never `latest`. The package is private at first, and making
the repository public doesn't change that. Once the package is public, a new
image is public before its draft is published. That is acceptable, because
nothing points to it yet.

**The job that can write doesn't run packages' code** outside a container build.
The archives are built in a job that can only read, without caches.

**Every copy has its licences.** `npm run build` writes `licenses.txt`, with the
licence of each package that is really in the web app, of the font, of Tailwind,
and of the build tools that add helpers. `scripts/notices.sh` puts the Go
modules' and Go's own in front. A missing text or, for the web app, a licence
that isn't accepted, stops the build. CI checks the licences of the Go modules.
They are in each archive and in `/licenses` in the image.

**One script builds the archives,** here or in GitHub Actions. All are `.tar.gz`,
also for Windows, which has had `tar` since 2018. The same commit gives the
same files, as long as Go and npm are the same versions. The image isn't
reproducible.

**The version** is set when building, and `dev` otherwise. `gidora version`
prints it, and `getServerInfo` returns it.

**CI tries the image** and `compose.yaml` with real Docker when a file changes
that they are built from. Changes to only Go or Vue code don't start it, because
the other jobs cover them.

## Left for later

- Build provenance. GitHub offers it for private repositories only on
  Enterprise Cloud. Add `actions/attest-build-provenance` once the repository is
  public.
- `compose.yaml` still builds the image. It can use the published one once that
  is public.
- E3: `CHANGELOG.md`, which the release text links to.
- The programs for macOS, Windows and arm64 are built but not run anywhere.
