# Design tokens

**Status: final for v0.3** (design checkpoint 2026-12-03/04, owner reference `goops-ui-reference.html` v2). Code: `client/lib/design_system/tokens.dart` (the only place with literal values); the theme is built from it in `client/lib/design_system/theme.dart`.

Feel: calm, precise, dense. Warm gray neutrals, one blue accent, status colors reserved for status. Light and dark are both designed from the roles below (dark is not an inversion).

Naming rule: tokens are named by role, not by value (`status.danger`, not `red-500`). Screens never use literal colors, sizes or spacing (`grep -rnE "Color\(0x|Colors\.|fontSize:" client/lib/features` prints nothing).

## Color

| Token | Role | Light | Dark |
|---|---|---|---|
| bg.canvas | page background | `#FAFAF9` | `#161514` |
| bg.surface | panels, sidebar, inputs | `#FFFFFF` | `#1C1B1A` |
| bg.raised | menus, dialogs | `#FFFFFF` | `#242221` |
| bg.hover | hovered rows and nav items | `#F5F5F4` | `#242221` |
| bg.selected | selected segment, avatar | `#EFEEEC` | `#2C2A28` |
| border.subtle | dividers, panel borders | `#E5E3E0` | `#35322F` |
| border.strong | inputs, toasts | `#D5D2CE` | `#46423E` |
| text.primary | body and titles | `#1C1917` | `#F3F1EE` |
| text.secondary | metadata, helper text | `#5E5953` | `#AAA49E` |
| text.disabled | placeholders, inactive icons | `#A9A5A0` | `#6B6661` |
| accent.base | primary button, links, chart line | `#3A5FC7` | `#8AA6F2` |
| accent.hover | primary hover | `#2F50AD` | `#A3B9F5` |
| accent.subtle | selected nav item | `#EDF1FB` | `#1E2640` |
| accent.on | text on accent | `#FFFFFF` | `#0F1630` |
| status.success (.bg, .border) | online / passing | `#2F6B4F` (`#EEF3EF`, `#CADBD0`) | `#86B89C` (`#1F2722`, `#33443A`) |
| status.warning (.bg, .border) | degraded / warning, ICMP blocked, stale banner | `#85571A` (`#F7F1E6`, `#E3D3B5`) | `#CDA96C` (`#2A251C`, `#4A3F2C`) |
| status.danger (.bg, .border) | offline / failing, destructive actions | `#A3443B` (`#F8ECEA`, `#E6C7C2`) | `#D8897F` (`#2D201E`, `#4E3531`) |
| status.info (.bg, .border) | informational notes | `#3F5A9E` (`#EEF1F7`, `#CCD5E8`) | `#9DB0DA` (`#20242F`, `#363F57`) |
| focus.ring | keyboard focus (2 px) | `#3A5FC7` | `#8AA6F2` |
| scrim | behind drawer and dialogs | `#000000` 35 % | `#000000` 35 % |

Status colors are muted shades (sage, ochre, brick, slate; owner review 2026-12-04) that sit with the warm grays instead of saturated signal colors; they still pass AA. Unknown status uses `text.secondary` with its own icon: it is not a fault, so it gets no status color.

### Contrast (WCAG 2.2, computed 2026-12-04)

| Pair | Light | Dark | Requirement |
|---|---|---|---|
| text.primary on bg.canvas | 16.7 | 16.2 | 4.5 |
| text.secondary on bg.surface | 6.9 | 7.0 | 4.5 |
| accent.base on bg.surface | 5.8 | 7.2 | 4.5 |
| accent.on on accent.base | 5.8 | 7.5 | 4.5 |
| status.success / warning / danger on bg.surface | 6.3 / 6.2 / 6.1 | 7.7 / 7.8 / 6.4 | 4.5 |
| status fg on its own .bg (badges) | 5.6 / 5.5 / 5.3 | 6.8 / 6.9 / 5.8 | 4.5 |
| status.info on status.info.bg | 5.9 | 7.1 | 4.5 |
| text.disabled on bg.surface | 2.4 | 3.0 | exempt (disabled, placeholder with a visible label) |
| border.strong on bg.surface | 1.5 | 1.7 | 3.0: **known gap**, see below |

Known gap: input borders are below 3:1. Inputs are still identifiable by the label above them and the 2 px focus ring (accent, ≥ 5.8:1); raising `border.strong` is a follow-up for the v0.4 polish pass.

Status is never color alone: every status chip carries a Lucide icon and a text label. Devices: Online (circle-check, success), Degraded (triangle-alert, warning), Offline (circle-x, danger), Unknown (circle-help, text.secondary). Checks: Passing, Warning, Failing, Unknown, Paused.

## Typography

Inter (UI) and JetBrains Mono (hosts, addresses, ids), both SIL OFL 1.1, bundled in `client/assets/fonts/` (never fetched at runtime). Weights 400 / 500 / 600 only. Tabular figures wherever numbers line up.

| Token | Family | Size/Line | Weight | Use |
|---|---|---|---|---|
| text.title | sans | 24/32, -0.4 tracking | 600 | page title |
| text.title-mono | mono | 20/28 | 600 | device title (its address) |
| text.heading | sans | 16/24 | 600 | section heading |
| text.panel | sans | 14/20 | 600 | panel title |
| text.body | sans | 14/20 | 400 | default |
| text.body-strong | sans | 14/20 | 500 | emphasis, names in tables |
| text.label | sans | 13/20 | 500 | buttons, inputs, nav |
| text.small | sans | 13/20 | 400 | helper text |
| text.caption | sans | 12/16 | 500 | chip and KPI labels |
| text.meta | sans | 12/16 | 400 | "updated 4 s ago", timestamps |
| text.th | sans | 12/16, +0.5 tracking, upper case | 500 | table headers (the only all-caps) |
| text.mono | mono | 13/20 | 400 | IP, host, id |
| text.mono-small | mono | 12/16 | 400 | tags, inline addresses |
| text.brand | sans | 15/20, -0.2 tracking | 600 | "GoOps" wordmark beside the logo |
| text.initials | sans | 11/16 | 600 | avatar initials |
| text.numeric | sans tabular | 14/20 | 400 | table numbers |
| text.numeric-small | sans tabular | 13/20 | 400 | counts beside bars |
| text.kpi | sans tabular | 24/32 | 600 | KPI value |
| text.axis | sans tabular | 11/13 | 400 | chart axes |

## Space, shape, depth

- Space (4 px base): `s1` 4, `s2` 8, `s3` 12, `s4` 16, `s5` 24, `s6` 32, `s7` 48. Layout on the 8 px grid.
- Radius: `radius.sm` 4 (controls, chips), `radius.md` 8 (panels, menus, dialogs). No other radius.
- Border 1 px. Depth by surface tone and borders; one overlay shadow (menus, toasts, dialogs), no other elevation.
- Sizes: control height 32, table row 44 (comfortable, the v0.3 default), top bar 52, sidebar 232, max content width 1200.

## Logo

"Loop" (owner's final, `docs/design/logo/`): an open G ring interlocked with an O ring at half opacity, 48-unit grid, stroke 4. The app paints it (`client/lib/design_system/brand.dart`) in `text.primary`, so it follows the theme; the wordmark is "Go" 600 in text.primary + "Ops" 400 in text.secondary. Favicon and web app icons are rendered from `goops-app-icon.png` / `goops-app-icon-foreground.png`.

## Icons

Lucide (`lucide_icons_flutter`, ISC/MIT), outline at one stroke weight, sizes 14 / 16 / 20. Icons support labels; icon-only buttons have a tooltip and a semantics label. No emoji.

## Motion

- `motion.fast` 120 ms (hover, press), `motion.base` 200 ms (drawer, toasts, panels), curve `cubic(0.2, 0, 0, 1)`.
- Route changes have no transition. Reduced motion (`MediaQuery.disableAnimations`): every duration becomes 0.
- No looping, count-up or decorative animation.

## Breakpoints

compact < 600, medium 600-839, expanded ≥ 840 (logical px width), from `SizeClass.of` in `tokens.dart`.

## Charts

Latency line: `accent.base`, 1.5 px, no fill gradient; gridlines `border.subtle`; axes `text.axis` in `text.secondary` with units (ms, time). Missing intervals and engine gaps are drawn as gaps. Status colors appear in charts only for status.

## Component states

Components in `client/lib/design_system/components.dart` and `data_table.dart` (`GoButton` primary/secondary/ghost/destructive, `SearchInput`, `SelectBox`, `Segmented`, `StatusChip`, `GoBadge`, `GoTag`, `Box` panel, `PageHeader`, `GoTable`, `EmptyState`, `Skeleton`, `ActionsMenu`, toast, dialog). Each defines default, hover (`bg.hover` or `accent.hover`), pressed, focus (`focus.ring` 2 px), disabled (`text.disabled`) and loading (skeleton or inline spinner for actions under 1 s).
