# Changelog

## 2026-11-05 (Forecast tab matched to the video; calendar history; branch m6-flutter-app, not pushed or merged)
- Forecast tab follows the prototype video: no title row, Experimental label in the FORECAST HORIZON header, tiles Available Cash, 30D Projected Low, Inflows, Outflows, a view bar with the green plus and a Brief button (a sheet with real figures and Not available for the rest), a summary row (window, dip day, Min, History), a day card with Safe Solvency and Confidence Band, Start, Dip and Day N markers, a dated scrubber, and Calendar mode as two hard cards (Cash Flow Calendar with + Add Entry, then the calendar matrix).
- Calendar browses any month: previous and next arrows, a Month Year picker bounded by the business's first transaction, real past balances (Actual tiles and card) and forecast days in their month. Past months load one at a time.
- API (server): GET charts/cash-position accepts from and to (YYYY-MM-DD, at most 366 days, from 2000-01-01 to yesterday UTC) beside days, and every response carries first_day (earliest live transaction, or null). Additive, no migration. Go tests first, mutation checks on the span cap and the not after yesterday rule. docs/API_ALERTS_CHARTS.md updated. NOT deployed: Render builds from master, so the live server rejects from and to until this branch is merged and pushed; the app then shows "Past balances could not be loaded" and the forecast days still work.

## 2026-11-05 (Home, More and charts rebuilt from the owner's new videos; branch m6-flutter-app, not pushed or merged)
- Home rebuilt from the video `Screen Recording 2026-11-05 142027`: business row, cash position card (balance, Safe or Below reserve, reserve floor, room above it), three quick actions (Run forecast, Simulate, Transactions), a 30 day forecast preview with legend-less chart, lowest point and reserve status, and the warning sentinel. Weekly flow and category charts moved off Home. Left out: Brief, Sparky card and floating pill, Upload Inv. (no feature behind them).
- More rebuilt from the video `Screen Recording 2026-11-05 145808`: all 12 rows in the video's five groups with its Title Case names; rows with no server feature show Coming soon (Invoices, Digest, Audit Log, Push Sentinel). Weekly Executive Digest is a bottom sheet and Push Sentinel Settings a three tab dialog (Settings, Lockscreen Preview, History); both say push alerts and the digest are not available, and Save keeps choices for the visit only. Team and Permissions has the Members & Roles card and an Invite Member button that says inviting is not in the app yet.
- Header card: avatar with a green dot, app chip, email, Telemetry line, Sparky AI pill (tap says not in the app yet; the name will change later), bell, gear; the identity area opens a profile sheet (email, role, Executive Profile, Notification Sentinel, Sign Out).
- Executive Profile: the video's layout with Edit, download, camera, Upload Photo, Presets and delete buttons (each says it is not in the app yet) and every field; real values are the email, role (from GET members) and business name, the rest read Not set.
- Charts page (Pre-Shaped Visualizations): new Forecast & band and Accuracy tabs (GET charts/forecast-accuracy; the server decides the verdict).
- Shared forecast chart drawing moved to lib/features/forecast/forecast_line_data.dart. 456 tests pass, flutter analyze clean. Nothing seen on a phone; Edge run in progress.

## 2026-11-04 (video rebuild; branch m6-flutter-app, not pushed or merged)
- More is now System & Data with groups, a Back to More frame, and pages: Transactions (direction tiles), Charts (cash position, money in and out, spending), Provider connections (Sync now), Team and permissions (read only), Business settings, Sign out. Header shows the signed-in email.
- Forecast: previous and next day arrows, calendar legend, Rising days (was Inflow days), Start (D1) (was Today), stale forecast banner reads Runway not current.
- Fixes: sign-out clears cached user data and closes pushed pages; compact money rounds losses up; amber mark when the alerts check fails.

## 2026-11-04 (M7 Task 8 part 3, polish finished; branch m6-flutter-app, not pushed or merged)
- Charts (cash position, cash flow, forecast) use zero animation when the device asks to reduce motion (lib/shared/motion.dart). The splash accepts Enter, numpad Enter and Space. AsyncView error shows an icon and is a live region. Tests added for each (red first).
- Walkthrough re-read, gaps: More has one group only (rows for Invoices, Digest, Connections, Team, Audit Log, Profile, Push Sentinel are left out because no backend or app screen exists); Business Settings subtitle does not show the reserve (prototype does); no Ask Sparky pill (feature not built). Onboarding dots are mouse and touch only (no keyboard).

## 2026-11-04 (M7 Task 8 part 2, polish; branch m6-flutter-app, not pushed or merged)
- AsyncView spinner has the semantics label Loading. New shell tests: every tab lays out without an exception at 375, 768 and 1440 wide (test window, wide-screen layout not designed), and the spinner label.

## 2026-11-04 (M7 Task 8 part 1, Home restyle; branch m6-flutter-app, not pushed or merged)
- Home: cash position, cash flow and categories sections use SoftCard; the alert banner is a SoftCard row with a Critical or Warning ToneChip (tinted pink or amber). Summary text still verbatim. Tests in test/features/home/home_screen_test.dart.

## 2026-11-04 (M7 Task 7, More menu; branch m6-flutter-app, not pushed or merged)
- More: Settings row renamed Business settings; added a Sign out row in the alert colour. Tests updated in test/app_shell_test.dart.

## 2026-11-03 (M7 Task 6, Alerts tab; branch m6-flutter-app, not pushed or merged)
- Alerts tab rebuilt: a reserve sentinel card ("Operating reserve sentinel", "Floor set at ₦X" from the business reserve, and a rule note that makes no promise: an alert is a prompt to look at the numbers), an All alerts (n) | Active (m) control with real counts (Active = open; resolved alerts are not returned by default), and one soft row per alert, open first, with a severity chip (Critical, Warning), an Acknowledged chip, the title "Balance below reserve", the first day and "Band low is ₦X under your reserve" (reserve minus the band low on that day; hidden when it is not positive or a figure is missing). The empty state is "All clear".
- A row opens a bottom sheet "Alert details": the server's summary text unchanged, then First day below reserve, Band low that day, Middle estimate that day, Operating reserve, Short of the reserve by, and the linked Forecast run id (each shown only if the server sent it), and a note that alerts come from the experimental forecast. Open alerts have the same Acknowledge button as the row (shared widget `AlertAckAction`, same fixed wording for 409, 403, 404 and 429). The sheet reads the live list, so after a reload it shows the alert as it is now; acknowledging closes it.
- `AlertSummary` now also carries kind, first breach day, reserve, band low, middle estimate and run id, all optional.
- Left out on purpose: root causes, the AI explanation, the recommended action and Apply button, "Alert Push" (M8) and "Fix With AI" (M11).
- Verified: `flutter analyze` clean, 382 tests pass. Mutations caught: shortfall sign, the Active filter, the sheet staying open after acknowledge, showing a non-positive shortfall. Not seen on a screen or a phone; not run against the live API.

## 2026-11-03 (M7 Task 5, Calendar view; branch m6-flutter-app, not pushed or merged)
- A Trajectory | Calendar switch in its own hard bar on the Forecast tab (selected side black with yellow text, announced as selected). The horizon control above the views applies to both.
- Calendar view: "Cash flow calendar" with three counts (Days, Below reserve, Inflow days), filter chips with counts (All days, Below reserve, Inflow days; a filter with no matches says so), a 7-column grid with one tile per forecast day, and the card for the selected day under the grid (the same card as in the chart view). Each tile shows the day number, the balance and the change from the day before in short form (`₦4.5k`, `-₦1.5k`, `+₦200`), a month label on the first tile and on the 1st of a month, and is coloured: selected = yellow with a black outline, band low under the reserve = pink with a red border, a rise = mint, otherwise plain. Tiles are announced as "4 Nov 2026, balance ₦3,000.00, change -₦1,500.00, below reserve". "Below" uses the server's rule (equal to the reserve is not below); an inflow day is a strictly positive change.
- `formatNairaCompact` and `formatNairaCompactSigned`: integer math, truncate (never round up) to one decimal, amounts under a naira read `₦0`.
- Left out on purpose: scheduled-item dots (M9), weekday columns (the prototype's grid is a plain run of days). The 90 day case builds all tiles at once; fine at 90, revisit if horizons grow.
- Verified: `flutter analyze` clean, 370 tests pass. Mutations caught: `<=` for below, `>=` for inflow, swapped filter, rounding in the compact formatter. Not seen on a screen or phone. Tiles are about 40 dp wide at 360 dp, narrower than the 48 dp touch guideline (the prototype has the same grid); the tap target is the whole tile and about 70 dp tall.

## 2026-11-03 (M7 Task 4, Forecast tab; branch m6-flutter-app, not pushed or merged)
- Runway banner at the top of Forecast, from the stored forecast: "Runway protected" (mint) when the band stays above the reserve for the horizon, "Dip ahead" (pink) naming the first day the band drops below it, "Runway not known yet" (tan) with no forecast. It says what the band does, never that something will happen. Hidden while loading or on failure (the card below shows Retry).
- Four KPI tiles, each loading on its own (one failing says "Unavailable" and leaves the rest): Available cash (latest cash position), Forecast low (the lowest band value in the horizon and its date; the same day the alert rule uses, which can differ from the dip day), Money in and Money out ("Actual, this week so far" from the weekly cash flow; the forecast has no in/out split, so these are actuals and labelled).
- Horizon card: a 7D, 14D, 30D, 90D control (selected = black with yellow text; announced as "30 days, selected"), a line naming the lowest estimate, a day card (day number and date, "Above/Below reserve" using the server's rule that equal is not a breach, the middle estimate, the band, and the change from the day before, with the first day measured from the last actual balance), Today, Dip and End markers, and a slider to scrub the days. The chart shows a dashed line at the selected day. The page starts on the dip day. Day change is derived from the stored median series (no separate `/forecasts/latest` call).
- Deviation from the plan: the Trajectory/Calendar toggle moves to Task 5 so that no half-built toggle ships. Also left out: the "Brief" and "+" buttons and the "Scheduled Payroll" chip (no backend), a user-visible "60D" (the server offers 7, 14, 30, 90), tap-on-the-chart to pick a day (not built).
- `HardCard` gained an optional fill; `formatNairaSigned` added (plus sign on gains).
- Verified: `flutter analyze` clean, 340 tests pass. Mutations caught: banner flipped, dip rule, reserve equality (`<` vs `<=`), money-out sign, low tile using the dip day instead of the lowest band. Not seen on a screen or a phone.

## 2026-11-03 (M7 Task 3, shell; branch m6-flutter-app, not pushed or merged)
- New tabs: Home, Forecast, Simulate, Alerts, More. The bar has the selected tab as a yellow pill (black outline, hard shadow) and a red count on Alerts (up to 9, then `9+`, hidden at 0 or while alerts load or fail). Tabs are buttons with a selected state, keyboard focusable, and read as "Alerts, 3 open".
- Header card as the first item of Home, Forecast, Simulate, Alerts and More (it scrolls away): the business's first letter in a yellow tile, the name (two lines at most), a "Demo" chip for the demo business, a bell with the open-alert count (opens Alerts) and a gear (opens More); both buttons are 48 dp. Left out on purpose because the app has no profile data: user name, avatar photo, plan chip, "Telemetry", and the green online dot.
- A "Top" button appears after scrolling 300 dp and scrolls the page back to the top (jumps when the system asks for reduced motion).
- Simulate says "Simulate is coming" with no scenarios or numbers. More lists Transactions and Settings, which open as pages that follow the selected business (until Task 7 builds the real More menu). The old Transactions and Settings tabs are gone from the bar.
- The shell moved from `lib/app.dart` to `lib/features/shell/`. Tab choice is now a Riverpod provider so the header and pages can switch tabs.
- Verified: `flutter analyze` clean, 315 tests pass; mutations caught: badge cap, counting acknowledged alerts, the bell opening the wrong tab, the Top threshold. Not seen on a screen or on a phone.

## 2026-11-03 (M7 Task 2, soft-style widgets; branch m6-flutter-app, not pushed or merged)
- New shared widgets in the prototype's quieter style: `SoftCard` (white, thin light border, soft shadow), `ToneChip` (green, amber, red, purple, blue, grey, yellow; optional icon; one line with an ellipsis; each tone's text passes 4.5:1 on its fill), `SectionLabel` (small grey capitals, announced as a heading), `AppSwitch` (green when on, black outline, disabled without a handler, spoken label), and `showAppSheet` (drag handle, rounded top, title and close button, scrolls when taller than 90 percent of the screen). The hard modal from the plan is left for M8 and M11, where it is first needed.
- Verified: `flutter analyze` clean, all tests pass; mutation caught: a chip tone with a text colour that fails contrast.

## 2026-11-03 (M7 Task 1, tokens; branch m6-flutter-app, not pushed or merged)
- Added design tokens for the prototype's second half: `purple`, `purpleTint` (AI and Simulate), `amber`, `amberTint` (warnings), `mintTint`, `blueTint` (pale panels), `hairlineBorder` (soft surfaces), `slateLight` (hints). Values are approximations from the owner's video (compressed frames), chosen so text pairs pass 4.5:1; `amber` is a darker brown than the prototype's amber because the lighter one failed contrast on its tint. 16 new contrast tests.
- Detailed plan for the design rework: docs/superpowers/plans/2026-11-03-m7-design-rework.md (Tasks 1 to 9).
- Verified: `flutter analyze` clean, all tests pass.

## 2026-11-03 (M6 fix found in the first live Edge run; branch m6-flutter-app, not pushed or merged)
- Fix: leaving a screen (for example switching tabs) while a save was in flight threw "Using ref when a widget is about to or has been unmounted is unsafe" when the answer arrived. Found in the Edge run log after the owner pressed "Create forecast" against the live API. The same pattern was in the alerts acknowledge, the reserve save, the Home demo button and the no-business demo button. All five now use the provider container taken before the call, so the answer still reloads the data after the user has left. New test file test/leaving_during_call_test.dart (one test per site; the first three were seen failing before the fix).
- Verified: `flutter analyze` clean, 271 tests pass. Not mutation-checked beyond seeing the three failures before the fix.

## 2026-11-03 (M6 settings screen; branch m6-flutter-app, not pushed or merged)
- Settings tab: a business list that switches the selected business (held in memory, as before), the operating reserve, and Sign out. The reserve box is prefilled in plain naira (`1000.00`); Save reserve reads the text with `parseNairaToKobo` (integer math: no sign, at most two decimals, proper thousands commas, at most 100,000,000,000 naira, matching the API's 0 to 10000000000000 kobo), sends `PATCH /businesses/{id}` with `operating_reserve_kobo`, then reloads the business list. Bad text sends nothing and says "Enter an amount in naira, like 150000 or 150000.50." Fixed wording: 403 disables the button ("Only owners and admins can change the reserve."), 422 "That amount is not allowed.", 429 with the wait, lost connection. The button is off while saving.
- Every tab now has a real screen; the placeholder fallback in the shell is gone (a `switch` on the tab index).
- Verified: `flutter analyze` clean, 266 tests pass; mutations caught: naira read as kobo, missing busy guard, 403 not remembered. Not verified on a phone or against the live API, or with a real admin or viewer token. Switching tab rebuilds that tab's screen, so it refetches each time.

## 2026-11-03 (M6 transactions screen; branch m6-flutter-app, not pushed or merged)
- Transactions tab, read only: newest first, 25 a time (`GET /transactions?limit=25`), each row shows the narration (two lines, then an ellipsis), the date, the category as words and the signed amount (money out starts with a minus, money in is green). "Load more" sends the server's `next_cursor` unchanged and appends the page; it is off while a page loads, and a failed page keeps the rows already shown and lets the user try again. Pull to refresh starts over. Empty state "No transactions yet"; a first-page failure shows Retry; a row with a non-integer amount is refused as unreadable.
- The route has no API document; the contract was read from internal/ledger (handlers.go, model.go): items have `id`, `account_id`, `posted_on`, `amount` (kobo), `narration`, `category`, `created_at`, and the page has `next_cursor`. Page size 25 is the server default; the cap is 100.
- Added a shell test for the tab. Verified: `flutter analyze` clean, 236 tests pass; mutations caught: cursor not sent, busy guard removed. Not verified on a phone or against the live API; the transactions JSON shape is from the Go source and the 2026-10-14 Neon output, not from a live call in this session.

## 2026-11-03 (M6 alerts screen; branch m6-flutter-app, not pushed or merged)
- Alerts tab: open alerts first, then acknowledged ones, each with severity (Critical or Warning), the server's summary text and, while open, an Acknowledge button. Acknowledging sends the severity the user saw as `expected_severity`, then reloads (the Home banner uses the same list, so it clears too). Fixed wording: 409 `severity_changed` "This alert changed. Review it and acknowledge again." (list reloads), other 409 "This alert has already resolved.", 403 disables the button ("Your role can view alerts but not acknowledge them."), 404, 429 with the wait, lost connection. The button is off while a call runs. Empty state "No alerts". `AlertSummary` now requires a valid `severity`.
- Added shell tests (test/app_shell_test.dart): the Home banner opens Alerts, the Forecast tab and the Alerts tab show their screens.
- Verified: `flutter analyze` clean, 227 tests pass; mutations caught: hard-coded severity, missing busy guard, broken banner wiring. Not verified on a phone or against the live API, or with a real viewer token.

## 2026-11-03 (M6 Task 8; branch m6-flutter-app, not pushed or merged)
- Forecast screen on the Forecast tab: horizon picker (7, 14, 30, 90 days only), an always-present "Experimental" badge (`ExperimentalBadge` takes no parameters, so no caller can hide it), the band between lower and upper with the median line, the actual balance line and a dashed reserve line, a spoken chart summary, "Forecast is N days old" when stale, and a sentence when the band drops below the reserve. With no forecast: "No forecast yet" and "Create forecast" (`POST /forecasts`, then reload); a stale forecast offers "Update forecast". Fixed wording for 422 ("Not enough recent activity yet: needs 8 weeks of data."), 403 (button disabled, "Your role can view forecasts but not create them."), 409, 429 and a lost connection; server text is never shown. The 8 weeks figure is in the app text, taken from docs/API_FORECASTS.md.
- Verified: `flutter analyze` clean, 215 tests pass; mutations caught: badge removed, 403 disable removed, stale warning removed. Not verified on a phone or against the live API; the band chart was only checked through chart data in tests, not seen drawn.

## 2026-11-03 (M6 Task 7; branch m6-flutter-app, not pushed or merged)
- Home part 2: a weekly cash flow section (12 weeks, money in and out bars, latest week in text with a spoken summary) and a "where money went" section (30 days, outflow, up to six categories plus Other, each with amount, percent and a share bar). Shares go through integer math (`4250` reads `42.5%`, `5` reads `0.05%`); category names read as words (`airtime_data` reads `Airtime data`); long names ellipsize on one line. Each section has its own loading, empty, error with Retry. Pull to refresh reloads all of Home.
- Verified: `flutter analyze` clean, 205 tests pass; mutations caught: percent formatting, name ellipsis. Not verified on a phone or against the live API; bar colours and layout were only exercised in tests.

## 2026-11-03 (M6 Task 6; branch m6-flutter-app, not pushed or merged)
- Home part 1: the cash position card (latest balance, a 90 day line chart with a spoken summary of the latest balance and date range, "No transactions yet" with the demo action, error with Retry) and an alert banner that shows the server's `summary` verbatim for an open alert only; tapping it switches to the Alerts tab. A failed alerts call hides the banner and leaves the rest of Home. Money becomes a double only in `plotValue`. Added `fl_chart`. The demo error wording is now a shared function.
- Verified: `flutter analyze` clean, 195 tests pass; one mutation caught. Not verified on a phone or against the live API.

## 2026-11-02 (M6 Task 5 and the login flatten; branch m6-flutter-app, not pushed or merged)
- Login flattened to match the onboarding: no phone-shaped panel, a pale yellow header edge to edge under the status bar with the Solvix mark and a marked greeting, the form on the paper, scrolls with the keyboard. The dot pattern is one shared widget. The owner was not impressed by the look; UI polish is deferred on purpose (essentials first). 581a9aa.
- Task 5: business selection and demo bootstrap. `Business.fromJson` refuses a missing or mistyped field with a fixed message; `GET /businesses` list; the first business is selected by default and the choice is held in memory only (no persistence); with none, an empty state "No business yet" offers "Try the demo business" (`POST /demo/business`, empty body, 200 or 201). Fixed messages: 422 "You have reached the limit of 10 businesses.", 429 "Try again in N seconds." from `Retry-After` (singular for 1, "in a moment" with no value), a lost connection, and a generic one that never shows server text. The button is off while a call runs. The shell waits for the list before showing the tabs; Home shows the business name as a placeholder.
- `meProvider` and `businessesProvider` no longer retry by themselves (Riverpod 3 retries failed providers by default), so a failure shows Retry and the user decides.
- Verified 2026-11-02: `flutter analyze` clean, 186 tests pass. Mutation-checked: the double-tap guard, the 422 wording and the first-business fallback each make a test fail.

## 2026-11-02 (M6 Flutter app, later: Task 4, splash, onboarding, sign-in look; branch m6-flutter-app, not pushed or merged)
- Task 4: sign-in and app shell. `supabase_flutter` stores sessions in plain SharedPreferences by default (read in the package source), so the session is moved to `flutter_secure_storage` (Android keystore). A 401 gets one refresh and one retry, then signs out with "Your session ended. Sign in again." `AsyncView` shows loading, error with Retry, empty and ready, and explains a cold start after 4s. Five-tab shell with placeholder tabs. 3e1572b.
- Sign-in restyled to the prototype look (dot-grid paper, big rounded panel, Solvix mark, inset fields, yellow button). Sign in only: no create account, guest, tour, demo auto-fill, "256-bit" badge, remember-me or forgot-password. A disabled "Biometric passkey (coming soon)" button is the placeholder for later. 867fddf.
- Splash: the card rises, swells and bursts into a starburst, dashed ring and eight shards; the logo shoots out; stickers pop in tilted; then a smooth float with a soft ground shadow, three small blue cubes and three orbiting gold coins (each with a ground shadow on the logo's shadow line). Keyframes and timings come from the owner's CSS. It waits for a tap and never advances by itself. Reduced motion shows the finished frame. Card text is artwork ("SOLVIX RESERVE CARD", a figure in naira, "Cash Flow Ready"), not data; stickers read "CASH FLOW" and "FOR SMALL BUSINESS" instead of the prototype's unverified claims. b7147e8 to 33b936f, 2a629ed.
- Onboarding: three slides, shown once per device (flag in secure storage), then sign-in. Copy reworded to the no-predict rule and the forecast labelled experimental. Mobile layout: picture stage edge to edge under the status bar with soft rounded bottom corners and no outline, text right above a bottom bar with dots, Back and Next (light blue, green on the last slide) and a Skip button. The picture pops in with a bounce; the stage tints blend between slides; floating shapes bob; no brand chip, Tour label, pills or phone-shaped frame. The third picture (extra leg) was replaced by the prototype's coin-steps illustration. 987fed3, 4a88de1, 488f9fc, 1d95f71, a6834b2, f748f22, 7afbffd.
- Added design tokens sky, skyStrong, leaf, leafStrong (contrast tested) and `HardButton` variants and radius and shadow options.
- Dependencies added: supabase_flutter 2.18.3, flutter_secure_storage 11.2.0, flutter_riverpod 3.4.3. Verified 2026-11-02: `flutter analyze` clean and 148 tests pass. Several tests were mutation-checked (shadow line, zoom, button colour, edge to edge, no outline, tint blend); the splash coin no-squeeze test and most animation timing tests were not.

## 2026-11-02 (M6 Flutter app, branch m6-flutter-app, not pushed or merged)
- Added `mobile/` (Solvix, application id `com.example.solvix`): strict Dart analysis, `AppConfig` that reads build defines without echoing values, a `mobile` CI job (not yet run on GitHub, action not SHA-pinned, no path filter). 5c3dd2e.
- Added design tokens and theme following the prototype look (black outlines, hard shadows, paper background); tests check WCAG contrast of every text pair and the 8dp grid. Departures from the prototype are contrast fixes only. 2b44906.
- Bundled Plus Jakarta Sans and JetBrains Mono (SIL OFL 1.1, licenses included); added `HardCard` and `HardButton` with press motion, focus ring, reduced motion and a focus action for assistive tech. e6e34af.
- Added `formatNaira`, `parseApiDay`, `formatDay` and an `ApiClient` over `http` 1.6.0 that unwraps the envelope. `data` can be an object, an array or null (the business list is an array; some routes are 204). Non-JSON 5xx bodies and tokens never appear in exceptions. d864ae2.

## 2026-10-31 (alert acknowledge with severity, branch m5b-alert-ack, not merged)
- `POST /alerts/{id}/ack` now requires `{"expected_severity": "warning"|"critical"}`. If an open alert's severity differs, the call is a 409 `severity_changed` with the current alert in `error.details.alert`, and nothing is changed or audited. Why: a user who saw a warning could otherwise acknowledge a critical they never saw. Already acknowledged alerts stay idempotent.
- Migration 00008 adds `alerts.acknowledged_severity`, backfills existing acknowledgements, and constrains acknowledged rows to have one.
- An acknowledged alert now reopens only when the new severity is above the acknowledged one, so warning/critical flapping after an acknowledgement at critical no longer re-alerts. Why: each flip used to clear the acknowledgement.
- `scripts/neon-check.sh` sends the alert's severity on ack. Mutation-checked: the severity comparison, the rank comparison and the backfill each make a test fail. Not yet run on Neon.

## 2026-10-30 (Neon check of M5, MIGRATE_DATABASE_URL)
- Config refuses a SUPABASE_URL whose host ends in a dot. Why: the first Render deploy had `...supabase.co.`; keys still fetched and the app booted, but the token issuer never matched, so every real token got 401. Added `scripts/live-check.sh`, which passed 11 of 11 on Render after the variable was fixed.
- Added optional `MIGRATE_DATABASE_URL`: migrations use it, falling back to `DATABASE_URL`. Why: through the Neon pooler, migrations 00005 to 00007 failed with "prepared statement name is already in use" (SQLSTATE 08P01). Commit b70cd45. Added `scripts/neon-check.sh` (9a9565d).
- A pooled `MIGRATE_DATABASE_URL` is now refused at boot; `run` is tested to migrate on it (mutation-checked). cc18750.
- Added `Dockerfile` (golang:1.27-alpine to distroless nonroot, 24 MB), `.dockerignore` and `render.yaml` (free plan, Docker, `/healthz`, `checksPass` deploys, secrets `sync: false`). Why Docker: Render's native Go cannot pin a version and go.mod needs 1.27. Built and smoke-run locally only; never deployed.
- Owner ran the check against Neon: migrations 00001 to 00007 applied on a direct migrations URL with pooled queries (migrations 3.3s, 2.8s, 1.3s, 2.9s, 5s, 2.5s, 2.2s), and the M5 walk passed 15 of 15.

## 2026-10-29 (M5 alerts fix wave, branch m5-alerts-charts-demo, not merged)
- Alerts: a warning that escalates to critical reopens an acknowledged alert and clears the acknowledgement (audit action `reopen_alert`); a run with no forecast points no longer resolves a live alert; the business row lock is FOR NO KEY UPDATE. Commits a1102ee and 5fff4ae.
- Re-review fixes: an escalation of an alert that was only open is audited as `escalate_alert` (`reopen_alert` is for acknowledged alerts); added tests for critical-to-critical staying acknowledged and for the audit action; lock comment corrected.

## 2026-10-27 (M5 alerts, charts and demo, branch m5-alerts-charts-demo, not merged)
- Migration 00007 (never run on Neon): `businesses.operating_reserve_kobo` and the `alerts` table with a unique index of one unresolved alert per business. `PATCH /businesses/{id}` accepts `operating_reserve_kobo` (0 to 10,000,000,000,000 kobo, owners and admins).
- Alerts: `low_balance` rule (first day the band's lower balance is below the reserve; critical when the median is below it on any day), `run_forecast` and `evaluate_danger_zone` jobs chained after sync, `GET /alerts` and `POST /alerts/{alert_id}/ack` (idempotent, audited, viewer 403, resolved 409).
- Charts under `/businesses/{id}/charts`: `cash-position`, `cash-flow`, `categories`, `forecast`, `forecast-accuracy`. Every response carries a `state`; the forecast and accuracy charts are `experimental`. 60 reads a minute per user (burst 20) shared by the five routes.
- `POST /api/v1/demo/business`: one deterministic demo business per user (201 first call, 200 after), 3 a minute per user.
- Empty-business sweep test (`internal/server/m5_empty_business_test.go`) with a chi.Walk check that every M5 route is covered. Docs: `docs/API_ALERTS_CHARTS.md`.
- Final reviewer pass and the owner check are pending; nothing pushed or merged.

## 2026-10-26 (M4 run retention, branch m4-forecast, not merged)
- Migration 00006 (never run on Neon; 00005 is unchanged from its commit): `forecast_run_prunable` and `prune_forecasts(business)`; the delete guard allows deleting a run (and its points) only when it is older than 30 days and a newer run exists for the same business and horizon. Adds indexes on forecast_points (business_id, run_id) and forecast_runs (business_id, horizon_days, as_of, created_at, id); prune picks run ids once from this business's runs older than 30 days.
- Reviewer fixes (2026-10-27): the 429 for the daily limit carries `Retry-After` (seconds until the oldest counted run leaves the window); Run takes the per-business advisory lock before reading or inserting, so a concurrent prune cannot remove the run it returns.
- forecastrun: Run prunes first, then enforces the cap of 500 and a new limit of 16 new runs per business in 24 hours (`ErrRunLimitToday`, answered 429). 30 days and 16 a day are my choices.

## 2026-10-26 (M4 forecast routes, branch m4-forecast, not merged)
- POST /api/v1/businesses/{id}/forecasts (horizon 7, 14, 30 or 90; 201 new, 200 unchanged) and GET .../forecasts/latest?horizon_days=N, behind authz.Require (run_forecast: owner, admin, accountant; view_forecast: everyone), the uniform 404 for strangers and unknown businesses (review finding 9), strict input validation, and a per-user limit of 10 runs a minute (my default). Every response says experimental: true. See docs/API_FORECASTS.md.
- Verified with Docker running: full build, vet and test suite pass. Mutation-checked: the rate limit and the GET horizon check. NOT provable from outside: the middleware permission on POST, because the service re-checks the role itself.

## 2026-10-26 (M4 review fixes, branch m4-forecast, not merged)
- Forecast: stored daily net is the step of the median path and residuals are resampled per weekday (finding 2). The baseline refuses a window with under 20 active days or no activity in the last 14 days (finding 5; 20 and 14 are my defaults).
- Backtest: Zero and TrailingMean benchmarks, WAPE removed, running-total error reported, verdicts against the best other model (finding 1). Result: the baseline does NOT beat predict-zero on the seeded data.
- Migration 00005 (edited in place, unpushed, never run on Neon): runs sealed at commit (finding 3), model_params in the idempotency key (finding 8), deletes allowed only through purge_forecasts for a soft-deleted business (finding 6).
- Runs accept only horizons 7, 14, 30 and 90 (owner approved my recommendation), bounding stored runs per day; cmd/backtest finds the baseline by name.
- Re-review fixes: baseline renamed baseline-weekday-median-v2 with a pinned-output test; per-business advisory lock so the run cap holds under concurrent runs; WithClock copies the service.
- forecastrun: Latest takes a horizon, orders by as_of and returns stale_days (finding 4); balance and history read in one statement (finding 7); cap of 500 runs per business (my default).

## 2026-10-22 (M4 forecast core, branch m4-forecast, not merged)
- internal/forecast: Forecaster interface, naive same-weekday forecaster, baseline weekday-median forecaster with a simulated 80 percent band on the running total, 8-week insufficient-history rule, input hash, rolling-origin backtest, seeded invented businesses.
- cmd/backtest writes docs/forecast-backtest.md. On invented data the baseline had lower daily MAE than naive, but review showed that bar is weak: a predict-zero benchmark is about equal to or better than the baseline (see docs/SECURITY_LOG.md, M4 review). The band is miscalibrated.
- Migration 00005: forecast_runs and forecast_points, append-only (triggers refuse update, delete, truncate), band order and 56-day minimum enforced by CHECKs, one run per distinct input.
- internal/forecastrun: Run (authz run_forecast, re-checked in the transaction) loads the dense daily net flow of live accounts up to yesterday, stores the baseline forecast with its input hash and an audit row; a repeat on unchanged data returns the same run. Latest (authz view_forecast).
- Not yet: scheduled-item handling, an HTTP route, the run_forecast job. No new dependencies.

## 2026-10-22 (M3 jobs and provider sync, branch m3-jobs-sync, not merged)
- Migration 00004: jobs and provider_connections. Postgres job queue with lease, reaper, backoff, heartbeat; worker with graceful shutdown.
- Fake provider (a MOCK; registered only in development or staging with APP_ENV set and FAKE_PROVIDER_WEBHOOK_SECRET). Connection and manual sync routes, sync_provider handler, signed POST /webhooks/{provider}.
- Review fixes (65687cc): per-page commits, skipped invalid rows, opaque stored errors, job revival, per-provider delivery cap.
- Second review fixes: provider connection uniqueness is per business; long provider narrations are truncated to 500 runes, not dropped; dead jobs revive after 15 minutes (done after 1); the mock webhook secret must be 32 bytes or more.
- No new dependencies.

## 2026-10-22 (M2 third review fixes, master)
- CSV parser: balance rows with a figure or carry token (B/F, C/F, B/D) are rejected; any direction marker in an unmapped column flags it, with wider vocabulary and folding.
- Authz middleware logs the real cause of a failed role lookup.
- Ledger: 500,000 stored rows per user across all their businesses, deleted ones included.
- No new dependencies.

## 2026-10-14 (M2 ledger and CSV import, branch m2-ledger, not merged)
- Money: integer-kobo type and strict NGN amount parser. Ledger schema (migration 00002): financial accounts, imports, transactions with a unique dedupe key per account. CSV parser with limits and row-level errors, dedupe keys (v1), versioned rule-based categorizer.
- Ledger service and routes: accounts (create, list with computed balance), idempotent all-or-nothing CSV import in one transaction, cursor-paged transaction reads. Authz matrix grows to 30 actions (`create_financial_account`, `import_transactions`).
- API: `httpx.WriteErrorDetails` adds `error.details`; `business.Routes` takes variadic mounts; `server.Deps` gains `Ledger`. `{business_id}` routes grow from 7 to 12.
- Tests: end-to-end isolation, role, hostile-upload, pagination and concurrent-upload tests in internal/server/ledger_integration_test.go. Fixed a wrong kobo expectation in TestOverlappingStatementsUnion.
- Review fixes: CSV rejects an Amount column beside a debit/credit marker column and opening, closing and total balance rows; import locks the account FOR UPDATE; the upload slot is taken before the body is read; the response write deadline is extended with the read deadline; 500 causes are logged; `truncated` is exact.
- Second review wave: uploads take a separate permit (16, one per user) so slow uploads cannot starve imports; the direction-column check also inspects values; the balance-row pattern is anchored and covers abbreviations; row-cap refusals happen before any insert and count toward the hourly cap; migration 00003 indexes imports by business and time; the write deadline restarts after the body is read.
- A user can create at most 10 live businesses (422), serialised with an advisory lock so racing creates cannot pass the cap.
- No new dependencies.

## 2026-10-09 (verification, docs only)
- Owner ran the real Supabase token check and a boot against Neon: migration, /healthz, /me, create and list business all passed; tampered and forged tokens returned 401. Corrected plan step 5 (changing the last signature character does not invalidate an ES256 token). Details in PROJECT_STATUS.md.
- Added a test that the JWKS verifier keeps verifying cached keys during a JWKS outage and still rejects unknown kids. No new dependencies.

## 2026-10-09 (M1 complete, branch m1-identity, not merged)
Summary of M1 (identity, businesses, authz) by area; per-task detail is in the entries below.
- Schema and DB: businesses, memberships and append-only audit_events (UPDATE, DELETE, TRUNCATE blocked by triggers), goose migration runner with sanitised errors and a 60s timeout, WithTx helper.
- Identity: ES256-only JWT verifier against the Supabase JWKS (aud, iss, exp, uuid sub required; anonymous users rejected; boot fails if no keys load), bearer middleware with a generic 401.
- Authorization: role/action matrix (28 actions, default deny), authz.Require middleware, uniform 404 for strangers, 403 plus a denied audit row (detached context) for members lacking the role.
- Businesses API: /api/v1/me, /api/v1/businesses and members routes; member-change invariants (owner-only owner changes, no self role change, last owner protected under row locks).
- Hardening: per-user, per-write and failed-auth-per-address rate limits (TRUST_PROXY off by default), cached /readyz, strict JSON decoding with a 1 MiB cap.
- Tests: 10 end-to-end authz tests with mutation proofs, concurrent last-owner race, route-gating chi.Walk test.
- Dependencies added: goose v3.28.0, golang-jwt/jwt v5.3.1, MicahParks/keyfunc v3.8.2 (jwkset v0.11.3 indirect), google/uuid v1.6.0, golang.org/x/time v0.15.0. Already present from M0: chi v5.3.2, pgx v5.11.0, testcontainers-go v0.44.0 and modules/postgres v0.44.0.
- Not yet done: real Supabase token check (owner merge gate), CI on GitHub, Neon test. See PROJECT_STATUS.md.

## 2026-10-09
- M1 fix wave (final review): /readyz is no longer rate limited (a shared bucket behind a proxy let outsiders drain it); the DB ping is cached for 3s instead. Migrate and startup now validate the database URL through the sanitised parser, return fixed-text connect errors and run under a 60s timeout. Denied audit rows are written with a detached context (5s bound) so a client disconnect cannot drop them. Tokens with is_anonymous set are rejected; NewJWKSVerifier fails fast when no keys load and its errors carry no URL. SUPABASE_URL must be https (localhost and 127.0.0.1 may use http); TRUST_PROXY uses strconv.ParseBool and junk values stop startup. authz.Require, business.Routes and server.New panic at wiring time without an auditor. Business names reject control characters (422, was a 500 for NUL). No new dependencies.
- M1 Task 9: added internal/ratelimit (token bucket per key, idle TTL plus 100k-entry LRU cap so client-controlled keys cannot grow memory) and wired it into the server: 600/min per verified user, 60/min writes per user (any method except GET, HEAD, OPTIONS), 60/min per client address charged only for failed authentication, 60/min per address on /readyz, /healthz unlimited. 429 uses the standard envelope with Retry-After. Client address is RemoteAddr unless TRUST_PROXY=true (then the last X-Forwarded-For entry); IPv6 collapses to /64. Dependency: golang.org/x/time v0.15.0 (promoted from indirect).
- M1 Task 8: added internal/server/integration_test.go, end-to-end proof through the real HTTP stack and a real Postgres: stranger 404 on every route, viewer writes 403 with denied audit rows, concurrent last-owner removal, soft-delete 404 on every route, duplicate member 409, malformed and oversized bodies. Tests only; no new dependencies.
- M1 Task 7 fix: service-level denials (ErrForbidden, ErrOwnerOnly, ErrSelfRoleChange, ErrLastOwner) on state-changing requests now write one denied audit row from the handler, outside the rolled-back transaction; 404, 409 and 400 outcomes write none, and a failed audit write is logged and still returns the same status. Added a chi.Walk test proving every {business_id} route needs authn and returns the uniform 404 to strangers.
- M1 Task 7: added authz.Require middleware and business HTTP handlers (/api/v1/businesses and members), wired into the server behind the bearer middleware, and main now runs migrations and builds the JWKS verifier. Strangers, missing and malformed business ids all return the same 404; a member lacking the role gets 403 and a denied audit row on writes (an audit failure is logged and still returns 403); invalid roles return 400; every service sentinel is mapped and unexpected errors return a generic 500. No new dependencies.
- M1 Task 6: added internal/business (businesses, members, change rules) and authz.ErrNoMembership. Caller role is re-read under row lock inside each transaction (handler-supplied role is ignored), owner rows are locked in one user_id-ordered statement so concurrent owner removals or demotions cannot leave zero owners, soft-deleted businesses behave as not found, unexpected errors surface only as ErrInternal. No new dependencies.
- M1 Task 5: added internal/audit writer (works with pool or pgx.Tx, result must be allowed or denied) and httpx.DecodeJSON (unknown fields, trailing data, null and empty bodies rejected, 1 MiB cap) with WriteDecodeError (413 or 400 fixed-message envelope). No new dependencies.
- M1 Task 4: added authn bearer middleware (exactly one `Bearer <token>` header, case-sensitive scheme, single space; generic 401 envelope for every failure; server log carries request id and a fixed reason class only, never the token). No new dependencies.
- M1 Task 3: added internal/authn JWT verifier (ES256 pinned, aud authenticated, issuer, exp required, uuid sub, single opaque ErrInvalidToken) and internal/testutil issuer. Dependencies: golang-jwt/jwt v5.3.1, MicahParks/keyfunc v3.8.2, google/uuid v1.6.0.
- M1 Task 2: added internal/authz role/action matrix (28 actions, default deny, ParseRole). Matches architecture section 9 (26 rows) and section 19 (use_chatbot, view_charts). No new dependencies.
- M1 Task 1: added core schema (businesses, memberships, audit_events), goose migration runner, WithTx helper. audit_events is append-only (UPDATE, DELETE, TRUNCATE blocked by DB triggers). Dependency: goose v3.28.0 (pgx stdlib is part of pgx v5.11.0).
- Review fixes: redacted Config formatting, fixed-message DB URL parse error, fatal error logged once, CI token read-only (see docs/SECURITY_LOG.md).
- M0 complete: added api entry point (config validation, bounded DB connect, graceful shutdown), .env.example, and GitHub Actions CI (actions/checkout v7, actions/setup-go v7).
- Added router with /healthz and /readyz (2s DB ping timeout, 503 envelope), pgx pool, and testcontainers helper. Dependencies: chi v5.3.2, pgx v5.11.0, testcontainers-go v0.44.0 (+ modules/postgres v0.44.0).

## 2026-10-08
- Added detailed M0 and M1 implementation plans; moved the Flutter install from M0 to M6 in the roadmap.
- Added the vertical-slice roadmap (milestones M0-M7) under docs/superpowers/plans/.
- Added architecture section 19 (AI features): three lanes, grounded-context and numeric-check guardrails, prompt-injection and CBN data-disclosure notes, phasing.
- Added `docs/MASTER_ARCHITECTURE.md` with the agreed architecture, plus fixes: job lease and reaper, UUID
  ids, one currency per business, provider gateway as a module, and a reduced free-tier MVP section.
- Added handoff files: AGENTS.md, PROJECT_CONTEXT.md, PROJECT_STATUS.md, TODO.md, CHANGELOG.md.
