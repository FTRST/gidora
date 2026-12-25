# C1: App skeleton and CI

Issue: [#1](https://github.com/occupysaas/gidora/issues/1)

## Decisions

**Type checking uses TypeScript 7.1 with `@vue/content-mapper`.** The trial
passed on 2026-12-25 with TypeScript 7.1.2 and the mapper at 4.0.0-alpha.19: it
reports errors in both the script and the template of a `.vue` file. Because
the mapper is an alpha, versions are pinned and `npm run check:canary` checks a
deliberately broken file on every web change. If a later version fails, switch
to `typescript-native-bridge` with `vue-tsc`. Editor support for this setup is
not published yet, so editors may still need their own TypeScript.

**CI picks jobs from the changed files.** `scripts/ci-changes.sh` holds the
rules, and a file it doesn't know runs everything. Documentation runs no tests.
`gate` is the one check to require before merging. Starting the workflow by
hand runs every job.

**The built web app is not committed.** `web/dist/` holds only a placeholder,
so parallel pull requests don't conflict over build output. A server built
without it starts and says how to build the app.

**Unknown `/rest/` paths return a JSON 404**, never the web app, so API clients
don't mistake a page for an answer.

**Licences are allow-listed.** Anything not on the list fails until someone
looks at it. A few licences are accepted for build and test tools only.

## Left for later

- ESLint: see [C5](c5-app-shell.md), which uses a smaller check for now.
- Page routing: C5.
