
## Run it with Docker

This starts Gidora and its database, then loads a demo with made-up people and
projects. It prints how to sign in. The image is for amd64 and arm64.

```sh
mkdir gidora && cd gidora
curl -fsSLO https://raw.githubusercontent.com/@REPOSITORY@/@TAG@/compose.yaml
echo GIDORA_VERSION=@VERSION@ > .env
docker compose up -d
docker compose run --rm gidora demo
```

Then open <http://127.0.0.1:8080>. Only your computer can reach it. To start empty
instead of with the demo, add your own account. This asks for a password:

```sh
docker compose run --rm gidora add-user -email you@example.com -name "Your name" -admin
```

The [README](https://github.com/@REPOSITORY@/blob/@TAG@/README.md#try-it) says more.

## Run the program itself

Each archive has one program and the licences of everything in it. It needs
PostgreSQL 18: `gidora help` lists the settings. The programs for macOS and
Windows are not signed, so these systems warn about them.

## Check what you downloaded

```sh
sha256sum --ignore-missing -c SHA256SUMS
gh attestation verify gidora_@VERSION@_linux_amd64.tar.gz --repo @REPOSITORY@
gh attestation verify oci://ghcr.io/@REPOSITORY@:@VERSION@ --repo @REPOSITORY@
```

[Running Gidora safely](https://github.com/@REPOSITORY@/blob/@TAG@/docs/security.md) says more.

Image: `ghcr.io/@REPOSITORY@:@VERSION@@@DIGEST@`
