# Build directory

Windows packaging assets for WreckScope (Wails v3). Non-Windows platform trees were removed — release is NSIS-only.

## Layout

- `config.yml` — product info / version / `wails3 dev` config
- `appicon.png` — source icon (`common:generate:icons` → `windows/icon.ico`)
- `Taskfile.yml` — shared tasks (UI build, bindings, icons)
- `windows/` — manifest, `info.json`, icon, NSIS (`nsis/project.nsi`)

## Package (preferred)

From the repo root:

```powershell
.\scripts\package-windows.ps1
```

That stamps version metadata from `config.yml` (or `-Version`), runs `wails3 task windows:package`, copies the installer to `dist\windows\`, writes `SHA256SUMS`, and verifies stamps.

CI (`.github/workflows/release.yml`) runs the same script, then GoReleaser attaches the draft release assets.

Binary-only (no installer): `wails3 task build VERSION=0.1.0` → `bin\WreckScope.exe`.
