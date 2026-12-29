# Stylelint baseline

`stylelint-baseline.json` records the current count for each rule in each CSS file.
`npm run lint:css` fails if any count rises or a new rule reports a finding.
Lower counts can be recorded with `node scripts/lint-css.mjs --update-baseline`.
The fixture test verifies that every dashboard-specific rule reports its own mistake.

The remaining literal colors have no token with the same computed value. The
values below are normalized to six-digit hex for comparison. The token work is
split by use: move syntax, graph, sleep and chart palettes into theme-aware
palette groups, then give each decorative gradient and fixed-contrast drawing
an exact named token. No existing color should be rounded to a nearby token.

- `#0e9fc6`, `#0f1b3d`, `#14509e`, `#16867a`, `#1c1c1e`, `#1e1e1e`, `#241f3a`, `#2563eb`, `#263a52`, `#2a1f77`
- `#2a2f6b`, `#2a4d12`, `#2b5b8c`, `#2b78c8`, `#2c2c2e`, `#2f6f4f`, `#2f6fd0`, `#2f80c8`, `#3a5ccf`, `#3d5878`
- `#3d8f4f`, `#3e6a1a`, `#48484a`, `#4a3b66`, `#4a5566`, `#4a6580`, `#4fc0b0`, `#5468d4`, `#557d25`, `#587090`
- `#627080`, `#6558ec`, `#6aaeff`, `#6b7280`, `#6db0e8`, `#6fe3f5`, `#71717a`, `#72c98a`, `#7a52c7`, `#7a5a1e`
- `#7a8b2b`, `#7aa7ff`, `#7c7c85`, `#86c9a2`, `#8a5cc2`, `#8a8a93`, `#8b9bf0`, `#8e949c`, `#93bde6`, `#9a9aa2`
- `#9aa0a6`, `#9ba1a9`, `#a1a1a6`, `#aab0ba`, `#b06f2a`, `#b4c464`, `#b58ce0`, `#c1543f`, `#d1453b`, `#d4d4d4`
- `#d8bc7d`, `#d99a1b`, `#dda05e`, `#dddddd`, `#e0760b`, `#e5836e`, `#f5f5f7`, `#fb923c`, `#ff6b6b`

The remaining numeric layers need names that describe the overlay they belong
to. Their current order must remain intact. Duplicate selectors, media-query
notation and the two important declarations need a cascade and browser support
review before changing them. The count file keeps these findings visible and
prevents new ones in the meantime.
