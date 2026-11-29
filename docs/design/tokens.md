# Design tokens — DRAFT

**Status: structure only. Values will be defined together with the owner in the design checkpoint before any screen code (v0.3).** Until that session, no Flutter theme, color or type value may be committed. Hard rule: no screen without a UX spec (docs/design/) and final tokens in this file.

Naming rule: tokens are named by role, not by value (`status.danger`, not `red-500`). Screens never reference raw scale steps.

## Color (light | dark)

| Token | Role | Light | Dark |
|---|---|---|---|
| neutral-0 … neutral-11 | surfaces, borders, text | TBD | TBD |
| bg.canvas / bg.surface / bg.raised | backgrounds | TBD | TBD |
| border.subtle / border.strong | dividers, inputs | TBD | TBD |
| text.primary / secondary / disabled | text tiers | TBD | TBD |
| accent.base / accent.hover / accent.subtle / accent.on | brand | TBD | TBD |
| status.success / warning / danger / info (+ .bg, .border, .on) | semantic | TBD | TBD |
| focus.ring | keyboard focus | TBD | TBD |

Document contrast ratio (WCAG AA ≥ 4.5:1 body, ≥ 3:1 large/UI) for every text/background pair in use.

## Typography

| Token | Family | Size/Line | Weight | Use |
|---|---|---|---|---|
| text.caption | sans | TBD | TBD | metadata |
| text.body | sans | TBD | TBD | default |
| text.body-strong | sans | TBD | TBD | emphasis |
| text.title | sans | TBD | TBD | page title |
| text.heading | sans | TBD | TBD | panel title |
| text.mono | mono | TBD | TBD | ip, host, id |
| text.numeric | sans (tabular) | TBD | TBD | table numbers |
| text.kpi | sans (tabular) | TBD | TBD | KPI |

## Space / shape / depth

- space: TBD scale (suggest multiples of 4).
- radius: TBD (suggest sm / md only).
- border: 1px. elevation: flat + one overlay shadow. density: row height comfortable 44, compact 34.

## Motion

- duration: TBD (suggest fast 120 ms, base 200 ms), curve ease-out.
- reduced-motion: no transitions beyond opacity.

## Breakpoints

compact < 600, medium 600-839, expanded ≥ 840 (px width).

## Component states

Every interactive component defines: default, hover, pressed, focus (focus.ring), disabled, loading — see ui-design skill, `ai-look-checklist.md` as review gate.