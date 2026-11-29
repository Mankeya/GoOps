# Anti-"AI look" checklist

Every line must pass. Record the result in the PR or screen spec.

## Bans
1. No gradient backgrounds, gradient text, glow, glassmorphism or blur panels (unless a token defines a purpose).
2. Not the default Material seed theme or purple/indigo accent; the theme comes from the project's tokens.
3. No emoji in UI, icons or copy. No decorative blobs or stock illustrations.
4. No card nested in card; not every block is a card. Use spacing, dividers and section headings.
5. No uniform "rounded-2xl + shadow" on everything. <= 2 radii, flat by default.
6. No centered marketing-style layouts in tool screens: align left, follow the grid.
7. No icon-in-colored-circle feature/KPI tiles. KPI = number + label + delta/sparkline.
8. No filler copy ("Welcome back!", "Seamless", "Powerful", "Unlock"), no lorem, no fake-looking data.
9. No more than one non-status accent usage per view; status colors only for status.
10. No default untouched framework widgets (stock app bar, FAB, tonal buttons) unless restyled by tokens.
11. No decorative animation; no count-up numbers; no skeleton shimmer longer than needed.

## Positive tests
- **Squint test:** blur the screen; the primary content and the most severe item still stand out.
- **Grayscale test:** every status is distinguishable without color (icon + label).
- **Alignment test:** all left edges and baselines fall on the grid; spacing uses only scale values.
- **Density test:** the screen shows the information the user needs without scrolling for the top task.
- **Token test:** search the code for literal colors and font sizes in feature code; the result must be empty.
- **Content test:** replace all data with realistic extremes (long hostnames, 0 items, 10,000 items, IPv6 addresses); layout holds.
- **Scale test:** 200% text size and narrow width: nothing overlaps or is cut off.
