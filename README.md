# gitter

A two-panel terminal UI for git, in the spirit of Midnight Commander, for a
workspace folder that holds many separate repositories.

- **Left:** every git repository below the folder, as a flat list. A `●` marks
  one with uncommitted changes, `!` one whose status could not be read.
- **Top right:** the changed files of the selected repository. The panel is
  hidden when the working tree is clean.
- **Bottom right:** the commits of the selected repository (newest 500), with
  the branch and its upstream ahead/behind in the title.

Built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) and
[Lip Gloss v2](https://github.com/charmbracelet/lipgloss). It only reads: git runs
with `GIT_OPTIONAL_LOCKS=0`, so it never takes the index lock.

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
| `r` `F5` | reload everything |
| `q` `F10` `ctrl+c` | quit |
