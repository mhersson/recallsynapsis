# Appearance

Settings offers the same five palette IDs, in order, as CAVU and Portal.
Recall Synapsis defaults to Ex Libris. Appearance is a separate choice.
Catppuccin uses Latte in light mode and Mocha in dark mode.

The browser stores the ID under `palette` in local storage and either
`light` or `dark` under `theme`. System removes the theme key and follows
`prefers-color-scheme`, including while the app is open. An invalid or
unavailable value falls back independently to Ex Libris or System. When
storage is blocked, changes apply to the current page.

Keep the allowlist and fallback in `web/public/look.js` (before paint) in
sync with `web/src/theme/theme.ts` (the picker and live appearance).
Colors are local to `web/src/theme/tokens.css`. The map always uses the
dark illustration colors. The rover has its own colors.

## Shared color anchors

Values are sRGB hex. Each pair gives light then dark. The columns map to
`--bg-dim`, `--bg0`, `--bg1`, `--fg`, `--aqua`, `--grey0` and `--bg-visual`.
Recall adjusts muted and status text on Catppuccin for contrast and uses
a darker text accent on Latte.

| Palette and ID | Mode | Page | Surface | Raised | Text | Accent | Muted | Selected |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Copper `copper` | Light | f5f4f7 | ffffff | f0eef3 | 25232b | a83d17 | 68636f | fbeee7 |
| | Dark | 17161b | 211f27 | 2c2833 | f1eef5 | f2a17e | b2aaba | 3e2a24 |
| Catppuccin `catppuccin` | Light | dce0e8 | eff1f5 | e6e9ef | 4c4f69 | 106a70 | 585c74 | e6d9f4 |
| | Dark | 181825 | 1e1e2e | 313244 | cdd6f4 | 94e2d5 | a2a8c1 | 382a45 |
| Stratus `stratus` | Light | f2f5fa | ffffff | f6f8fc | 132341 | 184fd6 | 586b87 | d5e5ff |
| | Dark | 0b1221 | 131e32 | 18263d | edf3ff | 8fbaff | a7b7d1 | 284171 |
| Ex Libris `exlibris` | Light | f5f5fb | ffffff | f1f0fb | 1c1b32 | 6342be | 60617b | ebeafe |
| | Dark | 10121e | 191c2c | 22263b | f4f3ff | bba5ff | 9ea4c1 | 2c3155 |
| Relay `relay` | Light | f4f5fb | ffffff | f7f8fd | 1a203e | 5940c9 | 596481 | efedff |
| | Dark | 0d1020 | 171b32 | 1d223c | f4f4ff | b6a3ff | aab4d4 | 2c2851 |
