# PitBoardz Electron overlay

This Electron companion displays a clock, runtime info, and a button to update
PitBoardz and restart MX Bikes. Riding telemetry still comes from the Go HUD.

The Windows installer always includes the complete app under
`plugins/pitboardz_data/overlay/release-<id>/`. It selects the installed copy in
`overlay/current.json`. The plugin launches that copy only from its SDK
`Startup()` callback. Installation does not launch the app or add Windows autostart.

Windows packages include only the English (`en-US`), Simplified Chinese (`zh-CN`),
and Spanish (`es`) Electron locale packs to reduce installer size. The PitBoardz
interface itself remains English-only.

## How the files fit together

- `src/main.js` runs in Electron's main process. It creates and controls the
  native overlay window.
- `src/plugin-connection.js` handles the private Windows pipe to the plugin and
  reads installer progress during updates.
- `src/preload.js` runs before the web page. It exposes a small, read-only API
  to the page without giving the page full Node.js access. It also forwards
  specific update and button-input requests to the main process.
- `src/index.html` and `src/renderer.js` run inside the Chromium renderer and
  draw the visible overlay. Style the HTML with Tailwind utility classes.
- `src/tailwind.css` imports Tailwind. The CLI compiles it into
  `src/generated/tailwind.css`, which is generated locally and not committed.
- `forge.config.js` tells Electron Forge how to package the app.

The packaged overlay follows the MX Bikes client area, including window moves,
display changes, and display scaling. Local previews fill the primary display.
It stays above normal windows, has a
transparent background, and passes mouse input through to the window below it,
except when the pointer is over an overlay button.
Press Ctrl+H to hide or show it. Press Ctrl+Shift+Q to quit it.

## Install and run in developer mode

Install dependencies once:

```bash
bun install --linker hoisted
```

Start the app in developer mode:

```bash
bun run dev
```

Developer mode opens a normal 960 by 600 window. It is focusable, resizable,
movable, and visible in the taskbar or Dock. It does not look for MX Bikes and
will stay open without the game running.

`bun dev` builds Tailwind CSS before opening the app and watches for class
changes while it runs. Reload the page to see edits; automatic page reload is
not configured. The CSS watcher stops when the app exits.

On macOS, local previews use a cached `Pitboardz.app` under `out/development`
so the Dock tooltip displays the app's name. The development launcher copies
Electron and sets the bundle name and icon without changing the installed
Electron dependency. Restart `bun dev` after changing launcher code.

The Electron process keeps running when its window is hidden. Press Ctrl+H to
show it again. Stop it with Ctrl+Shift+Q or from the terminal with Ctrl+C.

To preview the production overlay behavior, use:

```bash
bun start
```

This local preview does not require MX Bikes. A packaged app requires the
plugin's private pipe and launch token, even if someone supplies `--dev`.
Double-clicking the packaged executable exits without showing a window.

## Check and package

Build Tailwind CSS and check JavaScript syntax without opening a window:

```bash
bun run check
```

Create a packaged application for the current operating system:

```bash
bun run package
```

Create the configured ZIP distributable:

```bash
bun run make
```

`bun run package:windows` creates the Windows x64 folder. From the repository
root, `make installer` packages that folder, compresses it into the embedded
payload, and builds the Go installer. Players do not need Bun or Node installed.

Forge writes generated applications and archives under `out/`.
The start, package, and make scripts build Tailwind CSS first so the app always
includes local styles. Use `bun run build:css` to rebuild only the stylesheet.

## Update lifecycle

Both the existing Go HUD Update button and the Electron Update button call the
same Go updater. It downloads the installer without a byte limit and reports
download progress. The installer stages a fresh overlay folder before signaling
that the game can close. The game then exits, releasing its plugin and audio DLLs.

The old overlay stays alive to show installation progress from a private session
file. The installer backs up replaced files and restores them if a replacement
fails. It selects the new overlay only after all plugin files are installed.
The old overlay exits on the restart message; the installer waits for it, cleans
up unused release folders, and relaunches MX Bikes through Steam. The new
plugin's `Startup()` launches the new overlay.

Outside an update, losing the plugin connection closes the overlay. An installer
failure after game shutdown stays visible in the overlay. If automatic relaunch
fails, the installer reports the error; the installed version can be started by
launching MX Bikes manually. Manually running the installer requires the game
and any existing overlay to be closed.

Electron preferences live under `%APPDATA%/PitBoardz/overlay-<installation-id>`,
outside replaceable release folders. Development previews use a separate folder.
Temporary update progress lives under `%TEMP%/pitboardz-session-<id>/`.

## Troubleshooting visibility

`PitBoardz.log` in the MX Bikes save folder records the selected overlay executable,
process ID, successful authentication, and window readiness. Electron startup and
renderer failures are recorded in `overlay.log` inside its preferences folder above.
If the clock is hidden, Ctrl+H shows it again. Window tracking preserves this manual
visibility choice. Use `bun run test` for the window positioning regression tests.
## Product version

The root `VERSION` file controls the version for the entire PitBoardz release.
Forge reads it for standalone builds and supplies it to the packaged executable
and `package.json`. The source `package.json` intentionally has no separate
version. Edit `VERSION` to change it; environment overrides are not used.
