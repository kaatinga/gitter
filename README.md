# gitter

A two-panel terminal UI for git, in the spirit of Midnight Commander, for a
workspace folder that holds many separate repositories.

- **Left:** the git repositories below the folder, as a flat list, under a
  filter toolbar: **all**, **updated** (uncommitted changes or unpushed commits, the default) and
  **issues** (unresolved merge conflicts). Click a filter or press `1`, `2`,
  `3`. Switching keeps the cursor on the repository you chose when it is
  listed. Names are
  coloured by state: black on red with a merge conflict, red when the last
  pull failed or the status could not be read, black on light blue with
  uncommitted changes, black on orange with commits not pushed yet (and no
  uncommitted changes), the normal colour when clean.
- **Top right:** the changed files of the selected repository. The panel is
  hidden when the working tree is clean.
- **Bottom right:** the commits of the selected repository (newest 500), with
  the branch and its upstream ahead/behind in the title.

Built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) and
[Lip Gloss v2](https://github.com/charmbracelet/lipgloss). It only reads: git runs
with `GIT_OPTIONAL_LOCKS=0`, so it never takes the index lock.

## Key bar

Press the key or click its entry in the function key bar at the bottom, as in
Midnight Commander. The bar starts with your own commands from
`~/.gitter.yaml` (see [Your own commands](#your-own-commands)), such as
Commit and Push, then gitter's own:

| Bar | Key | Also accepted |
|---|---|---|
| `⇧F8 Pull all` | Shift+F8 | F16 (what Terminal.app sends for Shift+F8), F8 |
| `F5 Reload` | F5, `r` | |
| `F10 Quit` | F10, `q` | |

Buttons 3, 4 and 5 of the Razer Tartarus keypad, configured with Karabiner in
[kaatinga/tarturus](https://github.com/kaatinga/tarturus), send Shift+F6
(Commit), fn+Shift+F7 (Push) and fn+Shift+F8 (Pull all). The fn keeps macOS
from turning F7 and F8 into media keys; Terminal.app then drops the Shift, so
Push also needs plain F7 among its keys, and Pull all takes plain F8. Cmd
combinations never reach a terminal program (Terminal.app keeps them).

With the mouse on, the terminal no longer
selects text on a plain drag: hold Option (iTerm2, Terminal.app) or Shift
(most others) to select.

## Pull all

Runs `git pull --no-edit` in every listed repository whose branch tracks a
remote branch (the others are skipped), eight at a time. The notification line shows
the progress, then a summary: updated, up to date, conflicts, failed, skipped.

When both sides have commits and git is not told how to reconcile them
(`fatal: Need to specify how to reconcile divergent branches`, or `Not possible
to fast-forward` with `pull.ff only`), the pull has fetched already and gitter
runs `git merge --no-edit <upstream>`, the upstream being the branch's remote
branch, usually `origin/main`. When the changes do not overlap that merge
commits by itself, and the notification line names it:
`git merge --no-edit origin/main: services/bcm, packages/rest`. When they do,
it is a conflict like any other.

### What gitter merges without you

Only changes that are not disputes: nothing either side has is dropped, and
gitter never picks one side over the other.

- **`go.mod`:** git's line merge calls it a conflict when the two sides
  changed neighbouring lines, such as different dependencies bumped in the
  same `require` block. gitter merges such a `go.mod` item by item instead:
  every `require`, the `go` and `toolchain` directives, and the rest of the
  file. Each item changed on one side only takes that change. When both
  sides changed the same item differently (two versions of one module, a
  module removed on one side and bumped on the other, two `replace`s, changed
  comments), it stays a conflict with the usual markers. The notification
  line names the repositories: `go.mod merged by module: services/bcm`.
- **`go.sum`, `go.work.sum`:** git's union merge keeps the lines of both
  sides; the files are sets of checksums.
- **Everything:** merges use the histogram diff, which lines changes up
  better than git's default and gives fewer false conflicts where code moved.

For this git calls gitter back as a merge driver (`gitter merge-driver
gomod`). The settings go to git as `-c` options on Pull all's commands, with
an attributes file in `~/Library/Caches/gitter/attributes` (a global
`core.attributesFile` of yours is copied into it): nothing is written into
the repositories or your git config, and merges you run yourself are
unchanged.

gitter does not resolve conflicts or rebase for you; it shows what went wrong:

- **Conflict:** git leaves the merge or rebase in progress, as on the command
  line, and the repository turns black on red. This comes from `git status`
  (unmerged files), so it stays red until the conflict is resolved.
- **Other failure** (network, local changes in the way, branches that cannot
  be fast-forwarded): the name turns red and a **Pull failed** panel shows the
  end of git's output for the selected repository. `F5` clears it.

git runs without a terminal and with prompts off, so a missing credential or
an ssh key passphrase fails the pull instead of freezing the screen. Use an
ssh agent or a credential helper. Commit, Push and Pull all never run at once.

## Your own commands

`~/.gitter.yaml` puts commands at the start of the key bar. gitter reads it
at start; without the file the bar has only Pull all, Reload and Quit.

```yaml
commands:
  - name: Commit         # the key bar label
    run: commit          # a shell command line, run in the selected repository
    key: shift+f6        # shift+f9, f11, ctrl+t…
    needs_changes: true  # optional: off while the repository is clean
  - name: Push
    run: commit push
    key: [shift+f7, f7]  # several keys: the bar shows the first
    needs_changes: true
  - name: Tag
    run: cosy tag
    key: shift+f9
    confirm: true        # optional: the first press only asks, a second press runs it
  - name: Deploy
    run: cosy go deploy
    key: shift+f10
    confirm: true
    timeout: 30m         # optional: how long it may run; 3m when left out
```

[`commit`](https://github.com/kaatinga/commit) stages every change, has
Mistral write the message and commits; `commit push` also pushes. It must be
on `PATH` and find `MISTRAL_API_KEY` in the environment gitter was started
from.

- A command runs with `/bin/sh -c` in the selected repository and gets no
  terminal: one that asks for input fails instead of waiting. It is stopped
  after its `timeout` (3 minutes unless set). One command at a time per
  repository.
- The notification line shows it running, then the commit message after
  “Added commit:” or the last line of its output, or its error in red. The
  repository is reloaded.
- `confirm: true` is for commands that push, tag or deploy: the first press
  shows “bcm: press ⇧F9 again to run `cosy tag`”, any other key or click
  cancels it.
- Shift+F5…F12 also answer to the F13…F20 that Terminal.app sends for them.
  Keys gitter uses itself, or another command's, are refused: the error
  shows in the notification line, and gitter starts without the file.

## Run

```sh
go install github.com/kaatinga/gitter@latest
cd ~/repos/cosygreen && gitter
```

`gitter [-depth n] [folder]`: the folder defaults to the current one. Repositories
are searched up to `-depth` levels deep (default 4). Hidden folders,
`node_modules` and `vendor` are skipped, and so is anything inside a
repository (submodules, nested clones).

## Keys

| Key | Action |
|---|---|
| `tab` / `shift+tab` | next / previous panel |
| `←` `h` / `→` `l` | to the repositories / to the right side |
| `↑` `k` / `↓` `j` | move |
| `pgup` / `pgdn` | page |
| `g` `home` / `G` `end` | first / last |
| your keys | your commands from `~/.gitter.yaml`, on the selected repository |
| click | select the repository, file or commit, and focus its panel |
| mouse wheel | scroll the panel under the pointer |
| `1` / `2` / `3` | list all / updated / issues |
| `r` `F5` | reload everything (gitter also re-reads every repository by itself every 30 seconds) |
| `q` `F10` `ctrl+c` | quit |
