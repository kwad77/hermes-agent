# Hermes Desktop Go Prototype

A platform-agnostic Go desktop control panel for an existing Hermes install.

This prototype uses [Gio](https://gioui.org/) for a native cross-platform GUI and deliberately talks to Hermes through the installed `hermes` CLI instead of importing Python internals. That keeps it useful for real installed profiles and avoids coupling the app to one checkout layout.

## Current capabilities

- Finds the active `hermes` executable from `PATH`.
- Shows install/profile facts from `hermes --version` and `hermes status --all`:
  - project path
  - Python version
  - model/provider
  - gateway service status/manager/PIDs
  - scheduled job count
  - active session count
- Shows `hermes mcp list`, which is useful for judging compressed MCP tool surface (`uvx mcp-compressor -c ...`).
- Shows `hermes dashboard --status`.
- Provides buttons to refresh, start the dashboard, and stop the dashboard.
- Provides first-class desktop surfaces for:
  - chat / mission control
  - Pincher + MCP compression evidence
  - enterprise readiness
  - permission center guardrails
  - guided setup checklist
- Exposes a topbar dark/light mode toggle. Dark mode is the default visual language; light mode is an explicit state for future full palette expansion.

## Build

This host did not have a system Go toolchain or GUI development headers installed. For dogfood, Go was staged under:

```text
/home/kwad77/tools/go1.26.4
```

Linux/aarch64 Gio build headers/libs were staged locally under:

```text
/home/kwad77/tools/gui-dev-root
```

Build with:

```bash
./scripts/build.sh
```

The binary is written to:

```text
bin/hermes-desktop
```

On a normal developer machine with Go and native GUI dev packages already installed, `go test ./... && go build ./cmd/hermes-desktop` should be enough.

## Dogfood verification

A non-browser point-click run should verify at least:

1. controlled display launches the app;
2. screenshot of Mission Control without glyph/radius artifacts;
3. click `Enterprise` and screenshot the enterprise readiness panel;
4. click the topbar theme toggle and screenshot the visible state change;
5. click `Tools` and screenshot the Permission Center;
6. click `Settings` and screenshot the Guided Setup checklist.

This host may need locally staged Xvfb helpers rather than the ambient `DISPLAY`. The successful dogfood path used a local Xvfb display `:77`, `matchbox-window-manager`, `xdotool`, `wmctrl`, and `scrot` under `~/tools/xvfb-root`.

## Design notes

- `internal/hermes` is pure Go and unit-tested; it is responsible for shelling out to Hermes and parsing command output.
- `cmd/hermes-desktop` owns the Gio UI.
- The first version is intentionally read-mostly. Mutating profile settings, editing config, and launching chat sessions should be added only after the status/control loop proves useful.
