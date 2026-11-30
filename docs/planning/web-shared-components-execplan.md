# One set of controls for every dashboard page

This ExecPlan is a living document. The sections Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective must be kept up to date as work proceeds. It follows `~/.claude/PLAN.md` as the repository's plan format.

## Purpose / Big Picture

The dashboard under `web/src` has grown page by page, and each page drew its own copy of the same few controls. The journal's search box has a magnifier and no border while the chats page's is a plain bordered box; an icon button is 28 pixels in one row and 34 in the next; a row of joined choices (Day, Week, Month, Year) marked the chosen one on some pages and not on others; the row of search, views and filters under a heading is laid out by a different hand-written class on each of a dozen pages. A person moving between pages sees the drift, and a fix to one copy never reaches the others.

After this change every page draws those controls with the same few components: `IconButton`, `SearchField`, `SegmentedControl` and `PageToolbar`, plus a compact `SettingsEmpty` and an inline `Loading`. To see it working, open the journal, the chats list, the feed, the passwords page and the photos library on one server: the search boxes look the same, the icon buttons beside them are the same size, the chosen view is marked the same way, and the toolbar rows have the same height, gap and room under them, in light and dark and at phone width.

## Progress

- [x] (2026-11-30) Audit of the controls every page uses, by four read-only reviewers: text entry, buttons and switches, page structure, overlays and stylesheet duplication.
- [x] (2026-11-30) The shared components, their styles and their tests (`web/src/components/sharedControls.test.tsx`).
- [ ] Move every page onto them, area by area (components, finance and health and shopping, photos and location, settings and access and passwords and agent, journal and feed and knowledge and coding, mail and calendar and chats).
- [ ] Remove the stylesheet rules no page uses any more, and turn per-page overrides of the shared look into nothing or into placement only.
- [ ] Look at every touched page at 1400 and 390 pixels, light and dark, and fix what does not match.
- [ ] Update `docs/coding/frontend-design.md` so the next page reaches for these.

## Surprises & Discoveries

- Observation: the chosen-segment style was written for `button.active` only, so every segmented control made of links never showed which one was open. Evidence: the journal's Day/Week/Month/Year on its period pages.
- Observation: `.icon-action` (28 pixels, its own hover) and `.icon-button` (34 pixels, another hover) were two families used for the same roles, about 320 sites between them, with about 30 per-page rules resizing one or the other.

## Decision Log

- Decision: two icon button sizes, `regular` 34 with an 18 pixel glyph and `compact` 28 with a 16 pixel glyph, and the glyph's size set by the button's stylesheet rather than by the icon's `size` prop. Rationale: the audit found glyphs drawn at 12, 14, 15, 16, 18 and 20 for the same role; letting the button decide makes two buttons side by side match without every caller agreeing. Date: 2026-11-30.
- Decision: `IconButton` always shows its label as a tooltip (the dashboard's own `Tooltip`), unless `isTooltipShown` is false. Rationale: an icon with no words needs its name on hover, and the code mixed `Tooltip`, native `title` and nothing.
- Decision: the search field looks like the other fields (bordered, the surface ground), with the journal's magnifier and clear cross. Rationale: it then matches the selects and text boxes beside it on every page, and keeps the one useful thing the journal had.
- Decision: a page's search, views and filters sit in a `PageToolbar` under the heading, as on the chats page; the heading's own slot (`PageHeadingActions`) holds actions that are not about the list. Rationale: the chats page is the one the owner asked others to match, and it was the majority layout.
- Decision: text buttons keep their classes (`primary`, `danger`, `button-quiet`, `link`) rather than a `Button` component; the duplicates (`destructive`, `agent-artifact-action`) are removed. Rationale: about 940 buttons already share one base rule, and a wrapper that only spells the class differently would churn every file for no visible change.
- Decision: out of scope here, written down for later: replacing the feed's "more" with the pager, a z-index scale and one floating-surface rule for menus and popovers, and the page width of the feed and journal.

## Outcomes & Retrospective

To be written when the work is merged.

## Context and Orientation

The dashboard is a React and TypeScript app in `web/src`, built with webpack (`cd web && NODE_ENV=production npx webpack`) into `internal/frontend/static`, and tested with vitest (`cd web && npx vitest run <file>`). Pages are in `web/src/pages`, shared pieces in `web/src/components`, and all styles in one stylesheet, `web/src/style.css`, with the design tokens (colors, spacing, radii) in `web/src/tokens.css`. Strings are in `web/src/i18n/en.ts`, `zh.ts` and `ja.ts`, and every new key goes in all three. `docs/coding/frontend-design.md` is the written set of rules for pages.

The shared components this plan adds:

`web/src/components/iconButton.tsx` exports `IconButton`. Props: `label` (required; the accessible name and the tooltip), `icon` (an element from `components/icons.tsx`, with no `size`), `size` (`'regular'` by default, or `'compact'`), `tone` (`'danger'`), `isPressed` (for a toggle; sets `aria-pressed`), `isTooltipShown` (default true), `to` (renders a router `Link`), `className` (placement only), and any other button attribute (`onClick`, `disabled`, `title` is not needed). It draws `<button class="icon-button [is-compact] [is-danger] [is-pressed]">`.

`web/src/components/searchField.tsx` exports `SearchField`. Props: `value`, `onChange(value)`, `label` (required; also the placeholder unless `placeholder` is given), `onSubmit(value)` (makes it a `form role="search"` that submits on Enter), `onClear`, `size` (`'regular'` or `'compact'` for a menu, picker or table column), `className`, `inputRef`, `inputProps` (autoFocus, autoComplete, a combobox's role and keys). The input keeps `type="search"`, which the "/" keyboard shortcut in `components/navigationShortcuts.tsx` looks for.

`web/src/components/segmentedControl.tsx` exports `SegmentedControl` and the type `SegmentedOption`. Props: `label` (required; the group's accessible name), `options` (each `{ key, label, to?, tone?, isDisabled?, accessibleLabel? }`), `selectedKey` (or null when none is chosen), `onSelect(key)`, `size` (`'regular'`, as tall as a toolbar's controls, or `'compact'` for a card or a chart), `className`. A link option sets `aria-current="page"` when chosen, a button option `aria-pressed`; both get the `active` class.

`web/src/components/pageToolbar.tsx` exports `PageToolbar` with `children`, `end` (what goes at the far end, usually the button that adds) and `className`.

`SettingsEmpty` in `web/src/components/settingsList.tsx` takes `isCompact` for the one-line empty message inside a menu, a card's section or a picker. `Loading` in `web/src/components/common.tsx` takes `isInline` for the line inside a menu, a row or a picker.

## Plan of Work

The migration rules, the same for every area:

Every `className="icon-action"` button becomes `<IconButton size="compact" ...>`, and every `className="icon-button"` button or link becomes `<IconButton ...>` (regular), with `aria-label` moving to `label`, a wrapping `<Tooltip>` removed (the component draws it), the icon's `size` prop removed, `danger` becoming `tone="danger"`, and an `active`, `is-on` or `pinned` class that marks a toggle becoming `isPressed`. Extra classes the stylesheet uses for placement stay in `className`. A site where an icon button must stay a different element (a `MenuButton` trigger, a `label` wrapping a file input) keeps its markup but uses the classes `icon-button` and `is-compact` instead of `icon-action`.

Every `<input type="search">` becomes `<SearchField>`, except the sidebar search combobox in `components/sidebarSearch.tsx`, which keeps its own markup. A search box inside a hand-made wrapper (the journal's `.journal-search` form) loses the wrapper.

Every `<div className="segmented">` whose children are choices becomes `<SegmentedControl>`. One whose buttons are separate actions with nothing chosen (the knowledge page's action groups) stays as it is.

The hand-written toolbar rows under a page's heading (`.conversation-toolbar`, `.feed-header`, `.journal-toolbar`, `.finance-toolbar`, `.health-toolbar`, `.book-toolbar`, `.photo-toolbar`, `.passwords-toolbar`, `.calendar-bar`, `.shopping-view-bar`) become `<PageToolbar>`, with the class kept only where the stylesheet needs it for something specific to that page. The bordered `.list-toolbar` inside the mailbox and knowledge columns stays, with its search box as a `SearchField`.

A hand-written `<p className="muted">{t('common.loading')}</p>` becomes `<Loading isInline />` (or `<Loading />` where it stands for a whole section). A bare muted paragraph that says a list is empty becomes `<SettingsEmpty isCompact>`.

## Concrete Steps

From the repository root, after editing an area:

    cd web
    npx tsc --noEmit
    npx vitest run src/pages/<area>
    npx eslint --max-warnings 0 <changed files>
    npx prettier --write <changed files>

Tests find controls by role and name, so a test that looked for `.icon-action` by class, or for a `title` attribute, changes to `getByRole('button', { name })`.

## Validation and Acceptance

All dashboard tests pass (`cd web && npx vitest run`, about 3,300 tests), `npx tsc --noEmit` is clean, and `make lint-ci` passes. Then, against a build, the pages named in Purpose show the same search box, icon button sizes, chosen-view marking and toolbar row, at 1400 and 390 pixels wide in light and dark.

## Idempotence and Recovery

Every step is an edit to source files on one branch; a wrong migration is reverted per file with `git checkout -- <file>`. Nothing touches the server or its data.

## Interfaces and Dependencies

No new packages. The components depend only on React, `react-router-dom`'s `Link`, `components/tooltip.tsx` and `components/icons.tsx`.
