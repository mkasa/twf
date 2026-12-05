twf - Tree View Find
===

twf is a standalone tree view explorer inspired by [fzf](https://github.com/junegunn/fzf).

<img src="screenshot.png" width=640>

Features
--------

- Standalone, usable from vim, the shell or any other program.
- Locate files through external programs such as fzf.
- Customizable previews.
- Optional inline display in the shell.

Installation
------------

### Using [Homebrew](https://brew.sh/) (macOS)

```sh
brew tap mkasa/tap
brew trust mkasa/tap
brew install mkasa/tap/twf
```

### Using [mise](https://mise.jdx.dev/) (Linux)

```sh
mise use -g github:mkasa/twf
```

The Linux binaries are static and built on RHEL 8, so they run on RHEL 8 and
later as well as on other distributions (amd64 and arm64).

### From source

```sh
go install github.com/wvanlint/twf/cmd/twf@latest
```

Releases are made by pushing a `v*` tag; see `.github/workflows/release.yml`.

Integrations
------------

### In .zshrc

```sh
twf-widget() {
  local selected=$(twf --height=0.5)
  BUFFER="$BUFFER$selected"
  zle reset-prompt
  zle end-of-line
  return $ret
}
zle -N twf-widget
bindkey '^T' twf-widget
```

### In .vimrc

```vim
function! Twf()
  let temp = tempname()
  execute 'silent ! twf ' . @% . ' > ' . temp
  redraw!
  try
    let out = filereadable(temp) ? readfile(temp) : []
  finally
    silent! call delete(temp)
  endtry
  if !empty(out)
    execute 'edit! ' . out[0]
  endif
endfunction

nnoremap <silent> <Space>t :call Twf()<CR>
```

### In .config/nvim/init.vim

```vim
function! TwfExit(path)
  function! TwfExitClosure(job_id, data, event) closure
    bd!
    try
      let out = filereadable(a:path) ? readfile(a:path) : []
    finally
      silent! call delete(a:path)
    endtry
    if !empty(out)
      execute 'edit! ' . out[0]
    endif
  endfunction
  return funcref('TwfExitClosure')
endfunction

function! Twf()
  let temp = tempname()
  call termopen('twf ' . @% . ' > ' . temp, { 'on_exit': TwfExit(temp) })
  startinsert
endfunction

nnoremap <silent> <Space>t :call Twf()<CR>
```

Usage
-----

```sh
twf [flags...] [path]
```

The binary `twf` will output the path that you select in the tree view, so it is usable in scripts and from other programs.
For example, you can try the following commands:

```sh
cat $(twf)
cat $(twf --height=0.5)
vim $(twf)
```

It is also possible to locate and highlight a file given as an argument.

```sh
twf path/to/subdir/file
```

If the argument contains a wildcard (`*`, `?` or `[...]`), only the matching entries are shown and the cursor starts on the first match.
A wildcard in the file name is applied as the `ctrl-f` filter, so `*.pdf` below hides every file that does not match it throughout the tree, and `ctrl-f` can change or clear it.
When only the file name has a wildcard and no file in that directory matches, as with `twf '*.pdf'` where the PDFs lie only in subdirectories, the filter still applies and the cursor starts on the directory.
Quote the pattern so that the shell does not expand it.

```sh
twf 'path/to/subdir/*.pdf'
```

`-filter` sets the `ctrl-f` filter at startup, so that only matching files are shown while the cursor is placed as usual.

```sh
twf -filter '*.pdf' path/to/subdir/file
```

`-dirsOnly` hides all files, leaving the directories, for picking a directory.
Unlike the filter, it stays on when `ctrl-f` changes the filter, and a file given as the argument puts the cursor on its directory.
When several names start with a partial name given as the argument, the cursor goes to the first in display order that the filter does not hide.

### Wildcard syntax

By default, patterns follow Go's [`path/filepath.Match`](https://pkg.go.dev/path/filepath#Match): `*`, `?` and `[...]`.
`-glob zsh`, `-glob bash` or `-glob fish` makes the path argument, `-filter` and `ctrl-f` take the wildcards of that shell instead.

| `-glob` | Syntax |
|---|---|
| `zsh` | `EXTENDED_GLOB`: `*`, `?`, `[...]`, `(a\|b)`, `^pat`, `pat~excl`, `x#`, `x##`, `<1-10>`, `(#i)`, `(#l)`, `(#I)`, `(#s)`, `(#e)`, `(#cN,M)` and brace expansion such as `{a,b}` and `{1..3}`. Trailing glob qualifiers such as `(-.)` are dropped, and whitespace separates alternative patterns, as in the `-g` option of `_files`, so the patterns of zsh's completion functions can be given as they are. As in zsh 5.9, `(#i)` does not apply to `[...]`. Approximate matching `(#a1)` is not supported. |
| `bash` | `extglob`: `*`, `?`, `[...]`, `[!...]`, `?(...)`, `*(...)`, `+(...)`, `@(...)`, `!(...)` and brace expansion such as `{a,b}` and `{1..3}`. |
| `fish` | `*`, `?` and brace expansion such as `{a,b}`. |

```sh
twf -glob zsh -filter '*.(#i)(jpe#g|png)'
twf -glob bash -filter '*.@(xls|xlsx)'
twf -glob fish -filter '*.{xls,xlsx}'
```

A `-filter` pattern that cannot be parsed is reported on the standard error and ignored.

### Default keybindings

- `j`: Move down.
- `k`: Move up.
- `ctrl-j`: Move preview down.
- `ctrl-k`: Move preview up.
- `ctrl-f`: Type a filter such as `*.pdf` to hide all files that do not match. Press again to change it; an empty filter shows everything.
- `p`: Move to parent.
- `P`: Move to parent and collapse.
- `o`: Expand/collapse directory.
- `O`: Recursively expand/collapse directory.
- `Enter`: Select file and exit.
- `/`: Use an external program ([fzf](https://github.com/junegunn/fzf) by default) to find a file and highlight it in the tree.

### Flags

- `-autoexpandDepth <depth>`: Depth to which directories should be automatically expanded at startup. If `-1`, depth is unlimited. The default is `1`, meaning only the root should be expanded.
- `-autoexpandIgnore <regexp>`: Regular expression matching paths to ignore when auto-expanding directories at startup. Each path that's tested against the regex is relative to the twf root and does not begin with `/` or `./`, e.g. `foo/bar/qux`.

  For example, `^(\.git|internal/filetree/testdata)$` would ignore the `.git` directory at the root level as well as the `internal/filetree/testdata` directory.

- `-bind <keybindings>`: Keybindings for command sequences.

  This takes the following format:
  ```
  <keybindings> = <key>::<commands>[,<keybindings>]
  <key>         = "ctrl-a" | "a" | "esc" | ...
  <commands>    = <command>[;<command>]...
  <command>     = "tree:open" | "quit" | ...
  ```
  For example: `k::tree:prev,j::tree:next,enter::tree:selectPath;quit`.
  See below for the possible keys and commands.

- `-dir <dir>`: Root directory to browse.
- `-graphics <graphicMappings>`: Graphics per type of text span.

  This takes the following format:
  ```
  <graphicMappings> = <graphicMapping>[,<graphicMappings>]
  <graphicsMapping> = <span>::<graphics>
  <span>            = tree:cursor | tree:dir
  <graphics>        = <graphic>[,<graphics>]
  <graphic>         = reverse | bold
  <graphic>         = fg#<color> | bg#<color>
  <color>           = black | red | green | yellow | blue | magenta | cyan | white | brightred | ...
  <color>           = 0-255
  <color>           = <R><G><B>  # In hexadecimal
  ```
- `-height <float>`: Proportion (between 0.0 and 1.0) of the vertical space of the terminal to take up. If equal to 1.0, an alternative buffer will be used.
- `-locateCmd <str>`: The command whose output will be interpreted as a path to locate in the file tree, when called via the '/' key binding.
- `-loglevel <level>`: Logging priority. Empty disables logging. Follows the notation [here](https://godoc.org/go.uber.org/zap/zapcore#Level.UnmarshalText).
- `-preview <bool>`: Enable/disable previews.
- `-previewCmd <str>`: Command to create preview of a file. The sequence `{}` serves as a placeholder for the path to preview.
