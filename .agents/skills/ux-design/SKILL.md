---
name: ux-design
description: "Use before building or changing any screen, flow, navigation or dashboard: defining who the user is and their top tasks, information architecture, screen specs, empty/loading/error/stale states, real-time data behavior, forms, tables, charts usage, alerts and notifications UX, microcopy, accessibility and platform adaptation (web, desktop, mobile). Use it whenever someone says 'screen', 'page', 'flow', 'dashboard', 'user gets lost', 'confusing', or asks for a UI without a spec."
---

# UX design

Answers: **can the user find their way and finish their task without thinking?** Visual styling is the ui-design skill; code is flutter-development. Output of this skill is a written spec in `docs/design/`, not code.

## 1. Process (in order)
1. **Users and top tasks.** Name the user roles and list at most 5 top tasks each. Write them in `docs/design/ux-brief.md`.
2. **Information architecture.** Map every screen to a task. Nav labels use the glossary terms from the profile.
3. **Flows.** For each top task: start state, steps, success, failure, exit. Fewer steps wins.
4. **Screen specs** using `references/screen-spec-template.md`, one file per screen in `docs/design/screens/`.
5. **Review** with the checklist in section 9 before implementation starts.
A screen without a spec does not get built.

## 2. Navigation and structure
- Top-level nav <= 7 items; depth <= 2 levels; the user's location is always visible (active nav item + page title + breadcrumb for drill-down).
- One name per concept everywhere (nav, title, API, code). No synonyms.
- Drill-down path mirrors the domain: overview -> group -> item -> detail history. Every detail screen has a clear way back.
- Deep links: every screen state worth sharing has a stable URL/route (web and desktop).

## 3. Screen principles
- Each screen answers **one question** in <= 5 seconds; write that question in the spec.
- **One primary action** per screen; secondary actions visually and structurally subordinate.
- Progressive disclosure: summary -> detail -> raw data. Do not show everything at once.
- Operational tools show **problems first**: sort by severity then recency; healthy state is quiet (no celebratory visuals).
- Status is never conveyed by color alone: always icon/shape + text label.

## 4. States (all required in every spec)
| State | Rule |
|---|---|
| Loading | Skeleton matching the final layout; spinner only for actions under ~1 s |
| Empty | Says why it is empty and offers the next action |
| Error | What happened, what the user can do, retry; never a raw exception |
| Stale / offline | Show "updated 12 s ago" and a visible banner when realtime is disconnected; keep last data, mark it stale |
| Partial | Show what loaded; mark what did not |
| Populated | The designed state |

## 5. Real-time data
- Never reorder or shift rows under the user's cursor; apply updates in batches (>= 250 ms) and offer "pause updates" on dense tables.
- Highlight changed values briefly (<= 1 s), then settle. No count-up animations.
- Realtime is a hint; the user can always manually refresh.

## 6. Forms, tables, charts
- Forms: labels above fields, helper text shows format (e.g. `192.168.1.10`), validate on blur and on submit, keep input on error, mark required vs optional once. Destructive actions name the object and consequence; prefer undo over confirm where possible.
- Tables: sort, filter, search, sticky header, saved filters, bulk actions, row click opens detail. On compact screens turn rows into cards with the 2-3 most important fields.
- Charts: one question per chart; time range presets (1h, 24h, 7d, 30d, custom) shared across a page; axes with units; threshold lines for limits; **gaps are drawn as gaps**, never interpolated across missing data; shared tooltip with exact value and timestamp.
- Time: relative ("3 min ago") with absolute on hover/long-press; timezone visible in reports.

## 7. Alerts and notifications
One notification per incident open and per resolve; group related alerts; severity-ranked; acknowledge and snooze exist; muted/flapping state visible. Notification text: what, where, since when, link to the screen.

## 8. Copy
Sentence case. Buttons are verbs ("Add device", not "Submit"). Errors: cause + fix, no blame, no exclamation marks, no "Oops". Prefer plain words over jargon where an equal exists; keep protocol terms (ICMP, TCP) where the audience expects them. No filler text.

## 9. Review checklist
- [ ] Spec states the one question and the one primary action.
- [ ] All six states specified. Keyboard path and focus order specified (desktop/web).
- [ ] WCAG 2.2 AA: text contrast >= 4.5:1, UI components >= 3:1, touch targets >= 44 px (mobile), visible focus, labels for all controls, text scales to 200% without breaking.
- [ ] Responsive behavior specified for compact (<600 px), medium (600-839), expanded (>=840).
- [ ] Destructive actions protected. Copy uses glossary terms.
- [ ] Reduced-motion behavior stated.

## 10. Platform adaptation
Compact: bottom navigation, single column, cards. Medium: navigation rail, two panes where useful. Expanded: sidebar, tables, multi-pane. Desktop/web add keyboard shortcuts, hover details, context menus; mobile adds touch targets and pull-to-refresh. Same information architecture on every platform; only presentation adapts.

## References
- `references/screen-spec-template.md`, `references/examples-goops.md`.
- Docs: https://www.nngroup.com/articles/ten-usability-heuristics/ - https://www.w3.org/TR/WCAG22/ - https://m3.material.io/foundations/layout/applying-layout/window-size-classes - https://diataxis.fr/ (for help content)
