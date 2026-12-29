# Cadieux Creations

The launcher for all the Cadieux games (it was called Cadieux Games before 1.2.0). It downloads each game, keeps it up to date, and plays it.

Behind the scenes the package, program and data folder keep the name `cadieux-games` / `CadieuxGames`, so existing installs update in place and keep their games.

- **Linux (Ubuntu):** install `update/cadieux-games_<version>_amd64.deb`, then open **Cadieux Creations** from the app menu.
- **Windows:** download and run `update/CadieuxCreations-Setup-<version>.exe`. It installs just for you (no administrator password), adds Cadieux Creations to the Start menu (and the desktop if you leave that ticked), and shows up in Settings > Apps so it can be uninstalled like any other app. Uninstalling asks whether to keep your games and saves. The `CadieuxGames-<version>-windows.zip` is the portable version: unzip and run `CadieuxGames.exe`.
  Because the installer isn't code-signed, Windows SmartScreen may say it doesn't recognise it: choose **More info**, then **Run anyway**.

Games install for your user only (no admin password): `~/.local/share/cadieux-games` on Linux, `%LOCALAPPDATA%\CadieuxGames` on Windows.


## Download links

These always give the newest version, so they're safe to put on a website:

- Windows installer: https://github.com/zacadieux/Game-Launcher/raw/main/update/CadieuxCreations-Setup-latest.exe
- Ubuntu: https://github.com/zacadieux/Game-Launcher/raw/main/update/cadieux-creations-latest_amd64.deb
- Windows portable: https://github.com/zacadieux/Game-Launcher/raw/main/update/CadieuxCreations-latest-windows.zip

Links with a version number in the file name stop working when the next version is released.
## What it does

- Installs, updates and plays every game in `catalog.json`, plus any browser game or program you add yourself (drag a file onto the window).
- One download at a time, with pause, resume (half-finished downloads pick up where they stopped) and automatic retries.
- Auto-updates games, globally or per game, and can keep doing it in the background or start when you log in.
- If a game closes unexpectedly, shows the last lines it printed and keeps a full log.
- Per-game launch options, a release history for each game, repair (download again), search, filters, sorting and pinning.
- Works with a controller: D-pad or stick to move, A to play, B to back out, LB/RB to switch tabs, Y to check for updates.
- Updates itself: when `update/latest.json` has a newer version, the launcher offers **Update and restart**.

## How the launcher finds games

`catalog.json` lists every game. Each game points at a `latest.json` feed:

```json
{
  "build": 30504,
  "version": "3.5.4",
  "notes": "What changed",
  "linux":   { "file": "game_3.5.4_amd64.deb", "sha256": "…" },
  "windows": { "file": "Game-3.5.4-windows.zip", "sha256": "…" },
  "web":     { "file": "game-3.5.4.html", "sha256": "…" }
}
```

Files are fetched from the same folder as `latest.json` (or set `"url"` for a full link). A computer gets its own native build when there is one, otherwise the `web` build. A higher `build` (or `version`) shows **Update** in the launcher, and games update on their own when auto-update is on.

ClipSkip (a program, on the Programs shelf) publishes its builds in `games/clipskip/`: the Ubuntu `.deb` (installed system-wide, like Slinger's), the Windows zip and the browser version. The launcher installs the desktop build and only uses the browser one when there's no desktop build for the computer or the player picks it in Options. ClipSkip's Windows installer for people without the launcher: https://github.com/zacadieux/Game-Launcher/raw/main/games/clipskip/ClipSkip-Setup-latest.exe

Games with their own repo publish there: Heavy Diggin' from `zacadieux/Heavy-Diggin/update/`, Sea Seeker from `zacadieux/sea-seeker/update/`, The Collapse from `zacadieux/the-collapse/update/`, Underkarst from `zacadieux/Underkarst/update/` (run the repo's `publish-update.sh`). The browser games without a repo of their own (Slinger, Abyssal Salvage) live in `games/` here.

## Publish a browser game

```sh
./publish-game.sh slinger 1.0.0 ~/Downloads/slinger.html "First release"
git add -A && git commit -m "slinger 1.0.0" && git push
```

Use a `.zip` of the folder if the game has more than one file. Saves made in the game (localStorage) stay between updates.

## Add a new game

Add an entry to `catalog.json` with an `id`, `title`, `tagline`, `description`, `genre`, `accent` colour and a `feed` URL. Every launcher picks it up the next time it checks for updates. For native games, `exec` can name the program inside the download (`{"linux": "usr/games/mygame", "windows": "MyGame/MyGame.exe"}`); otherwise the launcher finds it.

A game can also set `"cover"` to an https link to a picture (for example a `cover.png` in its own repo). The launcher shows it on the shelf and the game page, and keeps a copy so it still shows offline.

For a program that installs and updates itself (like CADieux), use `"kind": "app"` with `"detect"` (where it's installed, per platform: `{"linux": ["/opt/cadieux/cadieux"], "windows": ["%LOCALAPPDATA%\\Programs\\CADieux\\CADieux.exe"]}`) and an optional `"url"` for its online version. The launcher opens the installed copy when it finds one, otherwise the online version, and never downloads or uninstalls it.

Entries go on the **Games** shelf unless they set `"type": "program"`, which puts them on **Programs** (CADieux, VidUp, LANShare and ClipSkip do). Players can also move anything between the two from its Options tab.

## Build the launcher

```sh
cd source
go test ./...
go build -o cadieux-games .
GOOS=windows go build -ldflags "-H windowsgui -s -w" -o CadieuxGames.exe .
```

Release a new launcher by bumping `Version` in `main.go`, building, and updating `update/latest.json`: open launchers offer **Update and restart**. To try a catalog before pushing it, run the launcher with `CADIEUX_GAMES_CATALOG=<url of your test catalog.json>`.

**Ubuntu programs on Windows (WSL).** If an app's Windows version won't install or run, the launcher can use its Ubuntu version through WSL (Windows Subsystem for Linux). In the app's Options tab on Windows, the *Ubuntu version (WSL)* section sets up WSL if needed, installs the app's `.deb` into it, and **Open** then starts it with `wsl.exe -e <path>`. If both versions are installed, a checkbox there picks which one Open uses. It works for any app whose catalog entry lists Linux `detect` paths.

**Browser-game saves.** Each browser game opens at its own address (`http://<id>.localhost:47821`), so it has its own browser storage. While it runs, the launcher copies that storage to `saves/<id>.json` in its data folder, keeping the copy before that as `<id>.prev.json`, and puts the save back before the game starts if the browser's copy is empty. Players can restore a backup from the game's Options tab. Games need nothing special for this: any game that saves with `localStorage` is covered.
