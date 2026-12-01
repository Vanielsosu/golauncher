# golauncher

Vibecoded with Deepseek API, use on your own risk.

A small terminal application launcher for X11 and Wayland, written in Go with
[bubbletea](https://github.com/charmbracelet/bubbletea) and
[lipgloss](https://github.com/charmbracelet/lipgloss).

Type to search, press <kbd>Enter</kbd> to run. The launcher reads `.desktop`
files, Flatpak, Snap and Nix application directories plus local `*.appimage`
files, ranks results by how well they match, completes command names and `man`
flags with <kbd>Tab</kbd>, and can switch the keyboard layout to `en_us` when it
opens.

## Features

- Ranked search over application names, binary names and `Exec` lines: exact
  match → prefix → word start → substring → `Exec`-only, with a stable order for
  equal scores.
- Application sources: XDG `.desktop` directories, Flatpak exports, Snap, Nix
  profiles, and `*.appimage` files.
- <kbd>Tab</kbd> completion for binaries in `$PATH`, AppImage names, and flags
  parsed from `man` pages (read in the background and cached per command).
- <kbd>Enter</kbd> runs the highlighted entry with its `.desktop` arguments when
  the query is just the program name; typed flags and arguments run verbatim.
- Arrow keys pin the selection: after <kbd>↑</kbd>/<kbd>↓</kbd> (or PgUp/PgDn,
  Home/End) <kbd>Enter</kbd> launches exactly the highlighted item and never
  substitutes a fuzzy match.
- Optional keyboard-layout switch to `en_us` on start, with an option to restore
  the previous layout on exit.
- UTF-8 input (Cyrillic included) and bracketed paste.
- Configuration file with interface language (English, Russian, French, Spanish,
  German, Italian, Portuguese, Chinese, Japanese, Korean), extra binary
  directories, custom entries and a favorites list.
- No daemon: the TUI is ready in under a millisecond.

## Requirements

### Build-time

| Dependency | Why it is needed | Install |
| :-- | :-- | :-- |
| Go **1.21+** | compiler (`go build`/`go install`) | `pacman -S go` / `apt install golang-go` / `dnf install golang` / `nix-shell -p go` |
| Network access | first build downloads the modules pinned in `go.sum` | only the first build; later builds use the module cache |
| *no C toolchain* | all dependencies are pure Go | — |

The Go dependencies themselves (`bubbletea`, `lipgloss`, `BurntSushi/toml` and
their transitive packages) are fetched automatically and are **not** installed
system-wide.

### Runtime

| Dependency | Needed for | Install (examples) |
| :-- | :-- | :-- |
| A terminal emulator | the launcher is a TUI window | `kitty`, `foot`, `alacritty`, `wezterm`, `xterm` |
| Monospace font with the glyphs of your language | readable text | see the table below |
| `man` from `man-db` *(optional)* | <kbd>Tab</kbd> completion of command flags | `pacman -S man-db` / `apt install man-db` / `dnf install man-db` |
| `mmsg`, `swaymsg`, `niri`, `hyprctl`, `xkblayout-state` or `xkb-switch` *(optional)* | keyboard-layout switching | comes with your compositor; on X11 `pacman -S xkb-switch` / `apt install xkb-switch` |
| `flatpak` *(optional)* | launching Flatpak applications | `pacman -S flatpak` / `apt install flatpak` |

None of the optional tools is required: features are detected at runtime and
simply stay disabled when a tool is missing. `.desktop`, AppImage, Snap and Nix
entries are read from the file system and do not need their CLIs.

### Fonts

The interface is plain text: Latin/Cyrillic letters, arrows `↑ ↓`, `★` for
favorites, and the localized strings of the selected language.

| `language` | Font requirement |
| :-- | :-- |
| `en`, `fr`, `es`, `de`, `it`, `pt` | any monospace font that covers Latin and its accents (almost every one does: DejaVu Sans Mono, Noto Sans Mono, JetBrains Mono, Fira Code, …) |
| `ru` | a font with Cyrillic coverage — the same fonts above cover it; avoid Latin-only bitmap fonts |
| `zh`, `ja`, `ko` | a **CJK** font with the right glyph set: Noto Sans CJK, Source Han Sans, Sarasa Gothic; without it the characters render as `□`/`?` |

Install examples:

```sh
# Arch
sudo pacman -S noto-fonts noto-fonts-cjk

# Debian / Ubuntu
sudo apt install fonts-dejavu-core fonts-noto-cjk

# Fedora
sudo dnf install dejavu-sans-mono-fonts google-noto-sans-cjk-fonts

# NixOS (~/.config/nixos/configuration.nix)
fonts.packages = [ pkgs.dejavu_fonts pkgs.noto-fonts-cjk-sans ];
```

Check the coverage of the installed fonts with fontconfig:

```sh
fc-list :lang=ru family | head   # Cyrillic
fc-list :lang=zh family | head   # Chinese (also :lang=ja, :lang=ko)
fc-match -s monospace | head     # what the terminal will actually use
```

CJK characters are double-width; the launcher prints one entry per line, so the
list stays aligned, but the hint line becomes wider in those languages. If
glyphs show up as boxes, install a CJK font (and restart the terminal).

## Installation

### One-off build (no installation)

```sh
git clone https://github.com/Vanielsosu/golauncher
cd golauncher
go build -trimpath -ldflags="-s -w" -o golauncher .
./golauncher
```

### Install into `$PATH`

```sh
go build -trimpath -ldflags="-s -w" -o golauncher .
install -Dm755 golauncher ~/.local/bin/golauncher   # per user
# or, system-wide:
sudo install -Dm755 golauncher /usr/local/bin/golauncher
```

### Install with the Go toolchain

```sh
go install github.com/Vanielsosu/golauncher@latest
```

The binary is placed in `$(go env GOPATH)/bin` (usually `~/go/bin`), which has to
be in `$PATH`.

Ready-to-run Linux binaries (amd64 and arm64) are attached to the
[releases](https://github.com/Vanielsosu/golauncher/releases) page.

## Usage

```sh
golauncher [flags]
```

The launcher is a TUI, so it should be started inside a terminal window. All
window-manager examples below open it in `kitty` with the window class/app-id
`launcher`, which is then floated and centered. Replace `kitty` with your
terminal and `golauncher` with an absolute path if the binary is not in `$PATH`.

### Keys

| Key | Action |
| :-- | :-- |
| ↑/↓, PgUp/PgDn, Home/End | move the selection |
| Tab | complete a binary name from `$PATH` (or an AppImage name); after a space, cycle through flags from `man` |
| Enter | run the highlighted entry, or the typed command line if it contains arguments or flags |
| Esc / Ctrl+C | quit |

### Search and selection

An empty query keeps the original `.desktop` order. As soon as something is
typed, results are ranked by match quality:

1. exact match with the name or binary;
2. match at the start of the name/binary (`term` → `Terminal`);
3. match at the start of a word (`manager` → `File Manager`);
4. match in the middle (`term` → `XTerm`);
5. matches found only in the `Exec` line (sorted last).

Within one tier results are ordered by match position; equal scores keep the
original order. The cursor jumps to the best match on every query change.

<kbd>Tab</kbd> fills in a candidate and also selects the matching list entry, so
<kbd>Enter</kbd> runs that entry with its `.desktop` arguments. Once the query
contains arguments or flags (`firefox --help`), <kbd>Enter</kbd> runs exactly
what was typed. After navigating with the arrow keys, <kbd>Enter</kbd> always
launches the highlighted item; fuzzy substitution is disabled until the query
changes.

### Application sources

`.desktop` files are read from:

- `$XDG_DATA_HOME/applications` (`~/.local/share/applications`);
- `$XDG_DATA_DIRS/*/applications` (default `/usr/local/share`, `/usr/share`);
- `/var/lib/flatpak/exports/share/applications` and
  `~/.local/share/flatpak/exports/share/applications` (Flatpak);
- `/var/lib/snapd/desktop/applications` (Snap) and
  `~/.nix-profile/share/applications` (Nix), when present.

Flatpak entries are matched by application name and by application ID
(`org.gnome.baobab`). File-forwarding markers are stripped from `Exec`
(`--file-forwarding`, `@@u %U @@`) because they cannot be launched directly, so
<kbd>Enter</kbd> runs `flatpak run … org.gnome.baobab`.

AppImages are discovered in `~/AppImages`, `~/Applications`, `~/AppImage` and
first-level subdirectories of `/opt`; additional directories can be listed in
`$GOLAUNCHER_APPIMAGE_DIRS` (colon-separated). A file has to match `*.appimage`
(case-insensitive) and be executable. The entry name is the file name without
the suffix, and it is started by absolute path, so spaces in the path are fine.
If a `.desktop` entry already launches the same AppImage — or an AppImage with
the same application identity, e.g. `osu!` and `osu` — the raw file is not listed
twice; a `.desktop` entry pointing at a deleted file is ignored, so a working
AppImage is never hidden.

## Keyboard layout

On start the launcher can switch the keyboard layout to `en_us`, so the first
keystroke is Latin. Backends are detected in this order:

1. `GOLAUNCHER_LAYOUT_CMD` — an arbitrary shell command (overrides everything);
2. MangoWM — `mmsg dispatch switch_keyboard_layout,<N>`;
3. Sway — `swaymsg input * xkb_switch_layout <N>`;
4. X11 — `xkblayout-state` or `xkb-switch` (only outside a Wayland session).

For other compositors pass your own command, for example:

```sh
# Hyprland
GOLAUNCHER_LAYOUT_CMD="hyprctl switchxkblayout all 0" golauncher

# niri
GOLAUNCHER_LAYOUT_CMD="niri msg action switch-layout 0" golauncher
```

Flags:

| Flag | Meaning |
| :-- | :-- |
| `-layout N` | layout to switch to, 1-based (default `1`, the first layout); `0` disables switching |
| `-restore-layout` | restore the previous layout when the launcher exits |
| `-timing` | print startup timings to stderr after exit (useful when started from a terminal) |
| `-config PATH` | use another configuration file |
| `-version` | print the version and exit |

## Configuration

The launcher reads an optional TOML file and creates a default one on the first
run:

- `$XDG_CONFIG_HOME/golauncher/config.toml` (usually `~/.config/golauncher/config.toml`),
- or the path passed with `-config`.

```toml
# Interface language: en, ru, fr, es, de, it, pt, zh, ja, ko.
language = "en"

# Extra directories scanned for executables, in addition to $PATH.
# "~" is expanded to the home directory.
bin_dirs = ["~/apps/bin", "/opt/custom/bin"]

# Entries pinned to the top of the list (marked with ★). Matched
# case-insensitively against the application name, the binary name or a custom
# entry name.
favorites = ["Firefox", "kitty"]

# Manually added entries: they behave like any other launcher entry.
[[custom]]
name = "My tool"
command = "~/apps/mytool --some-flag"
keywords = ["mytool", "tool"]
```

| Key | Type | Default | Meaning |
| :-- | :-- | :-- | :-- |
| `language` | string | `"en"` | interface language: `en`, `ru`, `fr`, `es`, `de`, `it`, `pt`, `zh`, `ja`, `ko`; locale variants like `pt-BR` or `zh_CN` are accepted, unknown values fall back to English |
| `bin_dirs` | array of strings | `[]` | extra directories for Tab completion of command names, in addition to `$PATH` |
| `favorites` | array of strings | `[]` | entries pinned to the top; matched by application name, binary name or custom entry name |
| `[[custom]]` | table array | `[]` | user-defined entries |
| `[[custom]].name` | string | required | label shown in the list (falls back to the command) |
| `[[custom]].command` | string | required | command line to run |
| `[[custom]].keywords` | array of strings | `[]` | extra words that match this entry when searching |

Notes:

- The file is created with comments on the first run; delete it to get the
  defaults back.
- A broken configuration does not prevent the launcher from starting: it falls
  back to the defaults and shows the parsing error in the status line.
- `favorites` and `bin_dirs` entries support `~`; both are also accepted with
  surrounding spaces.
- Custom entries are searchable by name and by keywords; pressing <kbd>Enter</kbd>
  on the highlighted entry (or typing its name) runs its command.

## Window manager integration

### i3 (X11)

```text
# ~/.config/i3/config
bindsym $mod+p exec --no-startup-id kitty --class launcher -e golauncher

for_window [class="launcher"] floating enable, border none, move position center
for_window [class="launcher"] resize set 800 530
```

### awesome (X11)

```lua
-- ~/.config/awesome/rc.lua
awful.key({ modkey }, "p", function()
    awful.spawn("kitty --class launcher -e golauncher",
                { tag = mouse.screen.selected_tag })
end, { description = "application launcher", group = "launcher" })

-- in the client rules table
{ rule = { class = "launcher" },
  properties = { floating = true, width = 800, height = 530, ontop = true,
                 focus = true, placement = awful.placement.centered } },
```

### MangoWM (Wayland)

```ini
# ~/.config/mango/config.conf
bind=SUPER,p,spawn,kitty --class launcher -e golauncher

window_rule=is_floating:1,stay_focused:1,is_overlay:1,app_id:launcher,width:800,height:530
```

`stay_focused` keeps new windows and activation requests from stealing focus
while the launcher is visible, and `is_overlay` keeps it above other windows.
Note that with `sloppy_focus=1` the pointer can still move focus: add
`confine_pointer:1` to keep the cursor inside the launcher, or set
`sloppy_focus=0` if you prefer click-to-focus.

### Hyprland (Wayland)

```ini
# ~/.config/hypr/hyprland.conf
bind = SUPER, P, exec, kitty --class launcher -e golauncher

windowrule = float, class:^(launcher)$
windowrule = size 800 530, class:^(launcher)$
windowrule = center, class:^(launcher)$
windowrule = stayfocused, class:^(launcher)$
```

Window-rule syntax changes between Hyprland releases; if a rule is rejected, check
the syntax for your version.

### niri (Wayland)

```kdl
// ~/.config/niri/config.kdl
binds {
    Mod+P { spawn "kitty" "--class" "launcher" "-e" "golauncher"; }
}

window-rule {
    match app-id=r#"^launcher$"#
    open-floating true
    default-column-width { proportion 0.35; }
}
```

## Development

```sh
go build ./...                       # build
go vet ./...                         # static checks
go test ./...                        # unit tests
go test -bench . -benchtime=300x .   # micro-benchmarks (scans, filter, launch)
```

Layout of the code:

| File | Purpose |
| :-- | :-- |
| `main.go` | flags, wiring, timing output |
| `model.go` | bubbletea model: filtering, ranking, Tab/Enter logic |
| `desktop.go` | `.desktop`/`$PATH` scanning, match ranking, `man` flag parsing |
| `config.go` | TOML configuration: defaults, loading, first-run file creation |
| `i18n.go` | interface strings for English, Russian and French |
| `appimage.go` | AppImage discovery and identity helpers |
| `launcher.go` | process launching, `Exec` sanitising |
| `layout.go` | keyboard-layout backends |
| `*_test.go` | unit tests and benchmarks |

## License

MIT — see [LICENSE](LICENSE).
