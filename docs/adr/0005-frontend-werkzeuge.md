# 0005: Ergänzungen zum geplanten Frontend-Stack

**Kontext.** Beim Aufbau zeigte sich, dass der Stack aus dem Plan weitere Bauwerkzeuge braucht. Alle sind nur zur Bauzeit nötig.

**Entscheidung.**
- `@inlang/plugin-message-format` als Paket: Paraglide lädt es sonst bei jedem Build ohne Prüfsumme von einem CDN.
- `@sveltejs/ts-content-mapper`: offizieller Baustein, ohne den TypeScript 7 keine Svelte-Dateien prüft.
- `svelte-check`, `@sveltejs/vite-plugin-svelte`, `@types/node`: Typprüfung und Build.
- `@fontsource-variable/ibm-plex-sans`, `@fontsource/ibm-plex-mono`: Schriften (OFL-1.1), lokal ausgeliefert.
- Tests der Frontend-Logik laufen mit dem Testwerkzeug von Node, ohne weiteres Paket.
- `openapi-typescript` unterstützt TypeScript 7 noch nicht und läuft deshalb getrennt über `npx`. Das Ergebnis ist eingecheckt.

**Folgen.** Kein zusätzlicher Code im Browser außer den Schriften.
