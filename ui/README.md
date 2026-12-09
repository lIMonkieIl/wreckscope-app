# WreckScope UI

Svelte 5 + Vite + Skeleton (`#lib` → `src/lib`).

```
src/
  App.svelte / main.ts / app.css
  lib/
    components/     # brand, TitleBar, dialogs, picker, field help, maturity
    features/
      recovery/     # orchestrator + shells; updates/ + map/ subfolders
      appearance/   # themes + ThemePicker
      settings/     # NumberSetting, SettingSwitch
```

```powershell
pnpm --dir ui install
pnpm --dir ui run check
pnpm --dir ui run spell
pnpm --dir ui run build
```

Spellcheck (`cspell`) covers the whole repo from root config — brand words live in `cspell-words.txt`.
