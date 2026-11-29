# Tokens template (`docs/design/tokens.md`)

Single source of truth. Code (e.g. Flutter ThemeData + ThemeExtension) is generated or hand-mapped 1:1 from this file. Values below are structure examples; choose and verify real values per project.

## Color (light | dark)
| Token | Role | Light | Dark |
|---|---|---|---|
| neutral-0 ... neutral-11 | surfaces, borders, text | scale | scale |
| bg.canvas / bg.surface / bg.raised | backgrounds | neutral-1 / neutral-0 / neutral-0 | ... |
| border.subtle / border.strong | dividers, inputs | | |
| text.primary / secondary / disabled | text tiers | | |
| accent.base / accent.hover / accent.subtle / accent.on | brand | | |
| status.success / warning / danger / info (+ .bg, .border, .on) | semantic | | |
| focus.ring | keyboard focus | | |
Document contrast ratio for each text/background pair that is used.

## Typography
| Token | Family | Size/Line | Weight | Use |
|---|---|---|---|---|
| text.caption | sans | 12/16 | 400 | metadata |
| text.body | sans | 14/20 | 400 | default |
| text.body-strong | sans | 14/20 | 600 | emphasis |
| text.title | sans | 20/28 | 600 | page title |
| text.heading | sans | 16/24 | 600 | panel title |
| text.mono | mono | 13/20 | 400 | ip, host, id |
| text.numeric | sans (tabular) | 14/20 | 500 | table numbers |
| text.kpi | sans (tabular) | 32/40 | 600 | KPI |

## Space / shape / depth
space: 4, 8, 12, 16, 24, 32, 48. radius: sm 4, md 8. border: 1. elevation: flat, overlay (one shadow definition). density: row height comfortable 44, compact 34.

## Motion
duration: fast 120 ms, base 200 ms. curve: ease-out. reduced-motion: no transitions beyond opacity.

## Breakpoints
compact < 600, medium 600-839, expanded >= 840 (px width).

## Naming rule
Tokens are named by role, not by value (`status.danger`, not `red-500`). Screens never reference raw scale steps.
