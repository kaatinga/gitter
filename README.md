# gitter

A two-panel terminal UI for git, in the spirit of Midnight Commander, for a
workspace folder that holds many separate repositories.

- **Left:** every git repository below the folder, as a flat list. Names are
  coloured by state: black on red with a merge conflict, red when the last
  pull failed or the status could not be read, black on light blue with
  uncommitted changes, the normal colour when clean.
- **Top right:** the changed files of the selected repository. The panel is
  hidden when the working tree is clean.
- **Bottom right:** the commits of the selected repository (newest 500), with
  the branch and its upstream ahead/behind in the title.

Built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) and
[Lip Gloss v2](https://github.com/charmbracelet/lipgloss). It only reads: git runs
with `GIT_OPTIONAL_LOCKS=0`, so it never takes the index lock.

## Commit and Push

Both buttons run [`commit`](https://github.com/kaatinga/commit) in the selected
repository: **Commit** runs `commit`, **Push** runs `commit push`. The tool
stages every change, has Mistral write the message and commits (and pushes).
It must be on `PATH` and find `MISTRAL_API_KEY` in the environment gitter was
started from. It runs in the background; the result (the commit message, or the
error) appears in the bottom line, and the repository is reloaded.

Press the key or click its entry in the function key bar at the bottom, as in
Midnight Commander:

| Bar | Key | Also accepted |
|---|---|---|
| `⇧F6 Commit` | Shift+F6 | F14 (what Terminal.app sends for Shift+F6) |
| `⇧F7 Push` | Shift+F7 | F15 (Terminal.app) |
| `⇧F8 Pull all` | Shift+F8 | F16 (Terminal.app) |
| `F5 Reload` | F5, `r` | |
| `F10 Quit` | F10, `q` | |

Commit and Push are grey while the selected repository is clean or a run is in
progress there. They have no single-letter keys on purpose: a stray keypress
must not commit and push.

The keys are buttons 3 and 4 of the Razer Tartarus keypad, configured with
Karabiner in [kaatinga/tarturus](https://github.com/kaatinga/tarturus): button 3
sends Shift+F6 (Commit), button 4 Shift+F7 (Push), button 5 Shift+F8 (Pull all). Function keys with Shift reach the program
in every terminal; Cmd combinations do not (Terminal.app keeps them).

With the mouse on, the terminal no longer
selects text on a plain drag: hold Option (iTerm2, Terminal.app) or Shift
(most others) to select.

## Pull all

Runs `git pull --no-edit` in every listed repository whose branch tracks a
remote branch (the others are skipped), eight at a time. The bottom line shows
the progress, then a summary: updated, up to date, conflicts, failed, skipped.

gitter does not merge or rebase for you; it shows what went wrong:

- **Conflict:** git leaves the merge or rebase in progress, as on the command
  line, and the repository turns black on red. This comes from `git status`
  (unmerged files), so it stays red until the conflict is resolved.
- **Other failure** (network, local changes in the way, branches that cannot
  be fast-forwarded): the name turns red and a **Pull failed** panel shows the
  end of git's output for the selected repository. `F5` clears it.

git runs without a terminal and with prompts off, so a missing credential or
an ssh key passphrase fails the pull instead of freezing the screen. Use an
ssh agent or a credential helper. Commit, Push and Pull all never run at once.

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
| Shift+F6 / Shift+F7 | Commit / Push the selected repository |
| mouse wheel | scroll the panel under the pointer |
| `r` `F5` | reload everything |
| `q` `F10` `ctrl+c` | quit |
