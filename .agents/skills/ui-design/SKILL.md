---
name: ui-design
description: "Use for visual design decisions: design tokens, color palette and dark/light themes, typography, spacing, radii, elevation, icons, component states, data-visualization styling, motion, and design-system specs. Use before writing any UI code to create the theme, and to review a screen so it does not look generic or AI-generated. Trigger on 'make it look professional', 'theme', 'design system', 'colors', 'fonts', 'looks like AI', 'polish the UI'."
---

# UI design

Answers: **does it look intentional, consistent and professional?** UX flows come from ux-design; code from flutter-development. Output: `docs/design/tokens.md`, `docs/design/components.md`, screen visuals in specs. Decide visuals **once, in tokens**; screens only consume tokens.

## 1. Order of work
1. Design brief: 3 adjectives for the product feel (e.g. calm, precise, dense), 2-3 reference products for *principles* (not to copy), target density.
2. Tokens (section 2-5) in `docs/design/tokens.md` using `references/tokens-template.md`.
3. Component specs (section 6).
4. Screen visuals per UX spec.
5. Review with `references/ai-look-checklist.md`; every item must pass.

## 2. Color
- Neutrals: one tinted gray scale, 10-12 steps (backgrounds, surfaces, borders, text tiers). Text tiers: primary, secondary, disabled.
- **One** brand/accent hue, chosen deliberately. Not the default Material seed purple, not indigo-violet gradients.
- Semantic set for status: success, warning, danger, info, each with `fg`, `bg-subtle`, `border` variants. Status colors are reserved for status; do not use them as decoration.
- Light and dark themes are both designed from the token scales (not an automatic invert). Verify contrast with a checker: text >= 4.5:1, large text and UI parts >= 3:1.
- Colorblind safety: status pairs differ in lightness and always carry an icon + label.

## 3. Typography
- One sans family for UI plus one monospace for IPs, hostnames, ids and logs. Open-license, bundled with the app (never fetched at runtime). Candidates: IBM Plex Sans/Mono, Source Sans 3, Public Sans, JetBrains Mono.
- Fixed scale, e.g. 12 / 14 / 16 / 20 / 24 / 32 with set line-heights; at most 3 weights (400/500/600). Body 14 on desktop/web, 16 on mobile.
- **Tabular (monospaced) figures for all numbers in tables, KPIs and charts** so columns do not jitter on updates.
- No all-caps except tiny labels; no more than 2 sizes per component.

## 4. Space, shape, depth
- 4 px base unit; spacing scale 4, 8, 12, 16, 24, 32, 48. Layout on an 8 px grid.
- Radii: at most **two** values (small for controls, medium for panels). Borders 1 px in a border token.
- Depth via borders and surface tone, not shadows. Elevation levels: flat and overlay (menus, dialogs) only.
- Density modes: comfortable and compact (table rows ~32-36 px compact). Operations tools default to compact on desktop.
- Reading width for text <= ~70 characters; dashboards use a modular grid with aligned edges.

## 5. Icons and motion
- One icon library, one stroke weight, sizes 16/20/24. Never emoji as UI icons. Icons support text, they do not replace labels for important actions.
- Motion explains change (state, hierarchy): 100-200 ms ease-out for controls, <= 250 ms for panels. No looping, parallax or decorative animation. Honor reduced-motion.

## 6. Components (spec each with all states)
Button (primary/secondary/ghost/destructive), input, select, checkbox/switch, table (row, header, hover, selected), badge/status chip, panel, tabs, dialog, toast, tooltip, empty state, skeleton, chart frame. For each: variants x states (default, hover, focus, pressed, disabled, loading, error), sizes, token mapping. A component without a spec is not used.

## 7. Data visualization
Chart palette from tokens: categorical <= 6 colors, sequential single-hue for magnitude. Lines 1.5-2 px, subtle gridlines, labelled axes with units, threshold lines. Status colors only for status. Sparklines in tables for trends. A KPI tile = number + label + delta/sparkline; no decoration.

## 8. Realistic content
Design with realistic seeded data (`core-sw-01`, `10.20.4.17`, `98.7 %`), never lorem ipsum, "John Doe" or round placeholder numbers.

## 9. Anti-"AI look" gate
Run `references/ai-look-checklist.md`. Main bans: decorative gradients/glow/glass, default Material theme, emoji icons, cards inside cards, rounded-everything with shadows, centered marketing layouts in tool UIs, icon-in-colored-circle tiles, filler copy.

## Quality criteria (verifiable)
- [ ] Every color, size, radius and spacing in a screen comes from a token (no literals in screen code).
- [ ] Palette: neutrals + 1 accent + semantic status only.
- [ ] <= 2 radii, <= 2 elevation levels, <= 3 font weights, one icon set.
- [ ] Both themes pass contrast checks; status distinguishable in grayscale.
- [ ] AI-look checklist passes.

## References
- `references/tokens-template.md`, `references/ai-look-checklist.md`, `references/examples-goops.md`.
- Docs: https://m3.material.io/ - https://www.w3.org/TR/WCAG22/ - https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html
