# M7: design rework on real data (app only)

Source of truth for the look: `docs/design/prototype-video-walkthrough.md`. Scope and order: `2026-11-03-prototype-parity-roadmap.md`. Owner answers (2026-11-03): keep the current Home sections in the new look; header shows the business name and an initial (no profile API); in/out tiles show last week's actual money in and out, labelled. Branch: `m6-flutter-app` continues (the app is one line of work). No backend change. Every task: tests first, `flutter analyze` and `flutter test` clean, one commit, docs updated.

## Rules for the whole milestone
- Real data only. Anything the prototype shows that has no source (root causes, AI text, factoring, confidence scores, "Live" labels, user name, avatar, plan chip) is left out or replaced by a plain honest label.
- Forecast and alert numbers keep the experimental label wherever they appear (the badge is always present on the Forecast tab; alert and runway text never says "will").
- Horizons are 7, 14, 30 and 90 (the server does not offer 60).
- Money text comes from kobo with integer math; doubles only for plotting.
- Existing screens keep working until their replacement lands; the tab bar is switched in Task 3 and the old tabs are removed in the task that replaces each.
- Fixed wording for errors; server text never shown.
- No new packages unless a task says so and you approve.

## Tasks

### Task 1: tokens
Add named colours: `purple` (text and fills for AI and Simulate, must pass 4.5:1 on card and paper), `purpleTint`, `amber`, `amberTint`, `mintTint` (runway banner fill), `blueTint`, `hairlineBorder` (soft surface border), `slateLight` (placeholder). Contrast tests for each text pair. Files: `lib/core/theme/tokens.dart`, `test/core/theme_test.dart`.

### Task 2: shared widgets in the prototype style
`SoftCard` (white or light fill, thin border, soft shadow), `ToneChip` (green, amber, red, purple, grey, yellow; optional leading icon), `SectionLabel` (small caps grey heading), `SwitchRow`-style toggle (green on, grey off), `showAppSheet` (bottom sheet with drag handle, rounded top, dimmed barrier, scroll-safe) and `AppModal` (hard-style modal with a yellow header band). Widget tests: states (focus, disabled), 360 dp fit, long text ellipsis, semantics labels. Files under `lib/shared/`.

### Task 3: shell, tab bar, header card, floating Top
Tabs: Home, Forecast, Simulate, Alerts, More. Yellow pill active tab with black outline and hard shadow; red count badge on Alerts from the open alerts count (hidden at 0, "9+" over 9). Header card on every tab (scrolls away): initial avatar tile with a green dot, business name, a chip showing "Demo" for the demo business, a bell with the open count (opens Alerts), a gear (opens More). Floating "Top" button after scrolling 300 dp (scrolls the active page to the top). Simulate tab: honest "Simulate is coming" placeholder in the soft style, no fake scenarios. The Transactions and Settings screens move under More in Task 7. Tests: tab switching, badge count and cap, the bell and gear targets, the Top button appears and scrolls, reduced motion. Files: `lib/app.dart` (shell), `lib/features/shell/*`.

### Task 4: Forecast tab, part 1 (banner, KPI tiles, view bar, horizon card)
Runway banner from `first_breach_day` and the reserve: "Runway Protected" (mint) with "Your forecast band stays above your reserve of ₦X for the next N days." when there is no breach; a pink "Dip ahead" state naming the first breach day otherwise; neutral state when there is no forecast. Experimental badge stays. KPI tiles: Available Cash (cash-position latest, account caption only if a real account name is available, otherwise "All accounts"), Projected Low and its date (lowest band-lower value in the horizon; label "Forecast low"), Money in last week and Money out last week (cash-flow chart, labelled "Last week, actual"). View bar: Trajectory | Calendar toggle. Horizon card: 7/14/30/90 selector, summary row (min and where), day card (balance median, band, net for the selected day from `GET /forecasts/latest`), Today/Dip/End markers, slider scrubbing days. No "Brief" and no "+" button (no backend); no scheduled-payroll chip (M9). Data: reuse `forecastChartProvider`; add a provider for `GET /forecasts/latest` points (net) with its own state handling.

### Task 5: Calendar view
Day tiles in a 7-column grid from the forecast points: day number, median balance (compact, `₦48.2M`-style, integer math), change from the previous day with sign and colour; selected tile yellow; below-reserve tiles pink-outlined, inflow days mint-outlined; stat tiles (Horizon, Below reserve days, Inflow days); filter chips (All, Below reserve, Inflow days); tap a tile shows its day card. No scheduled dots (M9). Tests: counts, filters, month wrap, 360 dp fit.

### Task 6: Alerts tab
Reserve sentinel card ("Floor set at ₦X" from the business reserve) with the rule text from the prototype reworded to match the product (no "never waiting until balance hits zero" promise), All | Active segmented control with real counts, alert rows (severity chip, title from the alert kind, first breach day, "Below reserve by ₦X" from reserve minus the band low), detail sheet (severity, first breach day, projected balance, reserve, shortfall, linked forecast run id, Acknowledge using the existing ack logic with `expected_severity`). Empty state "All clear". No root causes, no AI explanation, no recommended action, no "Alert Push" or "Fix With AI" buttons (M8, M11 later).

### Task 7: More tab
Grouped soft list: Business and account (Business settings opens the existing Settings screen with business switcher and reserve; Transactions; Sign out in crimson), plus rows for features appear only when they exist. Section labels in small caps. Move the Transactions and Settings screens here (they stay reachable from the header gear).

### Task 8: Home tab and polish
Home keeps the cash position card, cash flow and categories in the new surfaces, with the alert banner restyled as a ToneChip row. Then a pass over loading, empty and error states in the new style, 375/768/1440 widths, reduced motion, keyboard focus, and a re-read of the walkthrough to list anything missed.

### Task 9: verification
Full `flutter analyze` and `flutter test`; mutation checks on the runway rule, the badge count, the shortfall arithmetic and the day-tile counts; a run in Edge against the live API (same `--disable-web-security` throwaway profile, with your approval) and your video comparison; a Sonnet reviewer pass; docs and status updated. Phone build stays a separate step.

## Not in M7
Simulate content (M9), push and Sentinel settings (M8), invoices (M10), Sparky and the digest (M11), "Add entry", the Brief button, create account, biometric login.
