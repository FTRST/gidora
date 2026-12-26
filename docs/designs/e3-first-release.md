# E3: First-run docs and 0.1.0

Issue: [#30](https://github.com/occupysaas/gidora/issues/30)

## Decisions

**Which gaps may ship.** Everything planned for after 0.1.0, and whatever the
designs list under "Left for later", as long as [known gaps](../known-gaps.md)
says so. Not allowed: losing or corrupting data, showing a private project to
others, or a page that can't be used by keyboard.

**The quickstart is tested by CI.** A GitHub Actions computer starts clean, so
`scripts/smoke-compose.sh` runs the commands from the README there.

**Feedback goes to one short form.** It asks what someone wanted to do before
asking what was wrong. The home page links to it. The form reminds people not to
attach pictures of Jira, because of the clean-room rules.

**The demo shows every page.** It now has comments and a backlog.

**Screenshots** show the demo and are taken with a throwaway script. They are
replaced when they no longer look like the program.

**Release candidate first.** The release workflow has never run, so
`v0.1.0-rc.1` tries it before 0.1.0. The maintainer publishes both.
