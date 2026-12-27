# D3: Faster search for parts of names and texts

[Issue 296](https://github.com/occupysaas/gidora/issues/296)

## Why

Search fields look for a part of a name while someone types. An ordinary index
can't find the middle of a text, so PostgreSQL reads every row.

## How I looked

I listed every search for a part of a text and timed those that people type
into, with 126,000 issues and 20,500 accounts. Times are from one computer.

| Search | Before | After |
| --- | --- | --- |
| Issue picker, a key such as `PLAN-1` | 1.6–4 s | 0.1 s |
| Issue picker, a word that no title has | 150–190 ms | 8 ms |
| Issue picker, a word in half of all titles | 0.6–1 s | 0.3 s |
| Issue picker before typing | 0.9–1.2 s | 0.1 s |
| Issue suggestions in JQL | 250–980 ms | 200 ms |
| People suggestions in JQL | 200–780 ms | 70–140 ms |
| List of labels | 250–650 ms | 140 ms |

Old and new gave the same answers to each of these, for an administrator and a member.

## Decisions

**Most of the time wasn't spent on text.** The picker looked up the project's key
again for each issue, sorted all issues before anyone had typed, checked each
person for others with the same name, and collected labels twice. Now each happens
once, and names are only compared for the people shown.

**An index of three-character pieces for summaries**, from PostgreSQL's own extension
`pg_trgm`. It took 20 MB for 126,000 issues and adds about 0.2 ms when a summary
changes. The search takes the summary from the index and looks for text in keys
only in projects whose key fits. Text of digits, or of fewer than three characters, reads
all issues as before, because that is faster.

**Without the extension** everything works, only slower. When Gidora starts, it adds the
extension if the server has it and the account may, and then the index. It isn't a
migration, so the index also appears at the next start after someone adds the
extension. Building it stops changes to issues for a while: 18 s in the trial, once.

**No index for people, projects, groups, filters, labels, versions and components.**
Reading 20,500 accounts takes under 0.1 s. The others are far fewer. Labels need all visible
issues, which no index of words shortens.

## Not chosen

- A migration that needs the extension: some hosted databases don't have it.
- A separate search server: out of scope, and one more thing to run.
- Search by whole words, as JQL's `~` does: people type parts, also of keys.

## Limits

Words in very many summaries still take longer as a site grows, because the newest of
all matches come first.
