# Releasing Gidora

Only the maintainer releases. While the repository and the image's package are
private, no step makes anything public. **Once the package is public, step 2
already makes the image public**, before the draft is published.

## Steps

1. **Choose the version.** `0.2.0` for new features, `0.2.1` for fixes only,
   and `0.2.0-rc.1` to try things out. Add it to `CHANGELOG.md` through a pull
   request, since the release text links there.
2. **Tag the merged commit** and push the tag:

   ```bash
   git switch main && git pull
   git tag -a v0.2.0 -m "Gidora 0.2.0"
   git push origin v0.2.0
   ```

   The `release` workflow runs all of CI, builds everything, pushes the image
   `ghcr.io/occupysaas/gidora:0.2.0` and creates a draft release.
3. **Check the draft** on the releases page:
   - It has six archives and `SHA256SUMS`. Download the one for your computer
     and `SHA256SUMS`, and run `sha256sum --check --ignore-missing SHA256SUMS`.
   - `./gidora version` prints the version, and `THIRD-PARTY-LICENSES.txt` is
     there.
   - `docker run --rm ghcr.io/occupysaas/gidora:0.2.0 version` prints it too.
     Sign in first with `docker login ghcr.io` while the package is private.
   - The text is right, and a version with `-rc` is marked as a pre-release.
4. **Publish the draft.** This doesn't change who can see the image. The first
   time after the repository becomes public, also make the package public in its
   settings. **A public package can't be made private again.**

## If something is wrong

- **The workflow failed by chance,** such as a lost connection: run the failed jobs again. If it
  says that a release exists already, delete that draft first.
- **Before publishing:** delete the draft, the tag and the image version, fix
  the problem on `main`, and tag again.

  ```bash
  gh release delete v0.2.0 --cleanup-tag
  git tag -d v0.2.0
  ```

  Delete the image version on the package's page, under its versions.
- **After publishing:** never replace a version, because someone may have it
  already. Say what is wrong in its release text, and release a new version.

## Trying the build without a tag

This needs GNU tar, and changes nothing on GitHub:

```bash
./scripts/build-release.sh 0.2.0-test /tmp/gidora-release
./scripts/smoke-compose.sh   # the image and compose.yaml, needs Docker
```
