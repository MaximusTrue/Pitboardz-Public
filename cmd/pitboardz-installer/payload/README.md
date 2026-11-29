# Installer Payload Staging

This directory is the embed root for `cmd/pitboardz-installer`.

`make installer` builds `output/pitboardz.dlo` and the Windows x64 Electron app,
stages the installer files here, then embeds them in `output/pitboardz.exe`.
`overlay.zip` contains the complete packaged app, including its runtime, licenses,
and compiled Tailwind CSS. The installer extracts it into a fresh
`plugins/pitboardz_data/overlay/release-<id>/` folder and selects it in `current.json`.
It never starts the overlay; the plugin's `Startup()` owns that launch.
Generated payload files are removed by `make clean`; this README remains tracked.

Build with the product version from the root `VERSION` file:

```bash
make installer
```

Edit `VERSION` to change the plugin, installer, and overlay version together.
