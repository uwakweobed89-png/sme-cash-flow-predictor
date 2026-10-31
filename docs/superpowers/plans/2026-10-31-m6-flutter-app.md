# M6 Flutter App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Status:** DRAFT for owner review, 2026-10-31. Nothing built, nothing installed. Brainstorming questions were skipped at the owner's request ("go"); every choice marked MY CALL below is mine and open to override.

**Goal:** An Android app (with a web build for layout checks) on the live API: sign in, open or create the demo business, see cash position, forecast with its uncertainty band, alerts, transactions and settings.

**Architecture:** Flutter app in `mobile/`, feature folders, one `ApiClient` interface with an HTTP implementation and a fake for tests. The server shapes every series; the app formats and draws, and does no forecasting or aggregation. Auth through Supabase (token is attached to each API call). Every screen has loading, empty, error and (where relevant) forbidden states.

**Tech Stack:** Flutter stable (Android first), Dart in strict analysis mode, `fl_chart`, `supabase_flutter`, `flutter_riverpod`, `flutter_secure_storage`, `http`. Weight and reasons are in the package table below; none is installed until the owner approves the table.

**Spec:** Roadmap M6 (`docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md`), `docs/API_ALERTS_CHARTS.md`, `docs/API_FORECASTS.md`, the AI Studio prototype at `C:\Users\uwakw\Documents\sme-cash-flow-predictor (1)` (screens and flows only).

## Prerequisites (gates before Task 1)

1. **Build the alert change first** (`2026-10-31-alert-ack-severity-and-sticky-ack.md`, approved, unbuilt). It makes `expected_severity` required on `POST /alerts/{id}/ack`; building the client against the old shape wastes a task.
2. **Owner installs the toolchain** (not me, no silent installs): Flutter SDK, Android command-line tools, a JDK as `flutter doctor` demands. Disk weight is several GB. Run `flutter doctor` and paste the result; the plan assumes it is green for Android. Flutter version: whatever stable is current at install time, then pinned in `mobile/pubspec.yaml` and recorded in `PROJECT_CONTEXT.md`. I have not checked what that version is.
3. **Owner approves the package table.** Versions are resolved and pinned at install time after checking pub.dev; I have not verified any version or API below.

| Package | Why | Notes to verify before use |
|---|---|---|
| `supabase_flutter` | Sign-in, session refresh, so we do not hand-roll auth | Confirm where it stores the session by default. If it is not secure storage, supply a `LocalStorage` backed by `flutter_secure_storage` |
| `flutter_secure_storage` | Keystore-backed token storage on Android | Android minSdk requirement |
| `fl_chart` | In the roadmap; draws API series only | Confirm the band-between-lines API in the pinned version |
| `flutter_riverpod` | Async state with loading/error built in | MY CALL; plain `FutureBuilder` is the cheaper alternative if you want fewer dependencies |
| `http` | Small HTTP client | MY CALL over `dio`, which is heavier |

## Global Constraints

- Android first. iOS is out (no Mac, Apple fee undecided). The web build exists for layout checks only; no web release.
- Dart analysis: `strict-casts`, `strict-inference`, `strict-raw-types` on; no `dynamic`; no `!` on JSON values. JSON is narrowed from `Object?` with checks. Zero analyzer warnings.
- Money is integer kobo end to end. One formatter turns kobo into text with integer arithmetic only (no `double`). The only int to double conversion is at the chart plotting boundary, in one function.
- No client-side forecasting, aggregation or comparison of scores. `baseline_beats_zero`-style decisions stay server side.
- Forecast and any forecast-derived view always show an "Experimental" label and `stale_days` when above 0. Copy never says "predicts" or "will run out"; alerts are prompts to look at numbers (see `docs/API_ALERTS_CHARTS.md`).
- The server is the authority for access. The app may disable a control for a viewer, but must still handle 403 and 404 from every call.
- Secrets: Supabase anon key and API base URL come from `--dart-define-from-file=mobile/env.json`. `mobile/env.json` is gitignored; `mobile/env.example.json` is committed with placeholders. Access and refresh tokens are never logged, never in error messages, never in screenshots.
- Copy: sentence case, buttons say what happens ("Acknowledge alert", not "OK"), errors say what broke and what to do. No em or en dashes as punctuation.
- Quality floor: usable at 360 and 412 dp wide and with text scale 2.0; visible focus on web build; AA contrast; `Semantics` labels on charts (a text summary, since a chart is not readable by a screen reader); reduced motion respected.
- Every commit leaves `flutter analyze` and `flutter test` clean. Conventional commits.

## Review Focus

1. **Cold start.** First call after sleep took 11.9s on 2026-10-31 (Render documents about 1 minute). Show a "Waking the server" message after 4s, allow up to 75s, then an error with a Retry button. Never a bare spinner forever, never an immediate failure.
2. **Empty business.** Zero transactions: every chart returns `state: empty` or `no_forecast`; screens show an invited action, never a flat zero line or a crash.
3. **Expired or rejected token mid-session.** A 401 triggers one refresh attempt, then sign-out to the sign-in screen with a plain message. No retry loop.
4. **Viewer role.** Acknowledge and reserve edit are disabled with a reason; if the call is made anyway, 403 renders as "You do not have permission", not a crash.
5. **Long strings and large amounts.** Business names, narrations and category names up to their server limits at 360 dp and text scale 2.0 truncate without overflow errors; amounts up to 10000000000000 kobo and negative balances format correctly.

---

## File Structure

```
mobile/
  pubspec.yaml, analysis_options.yaml, env.example.json
  lib/main.dart, app.dart
  lib/core/config.dart            AppConfig from dart-define
  lib/core/money.dart             formatNaira
  lib/core/dates.dart             day parsing and display
  lib/core/api/api_client.dart    ApiClient interface, ApiException
  lib/core/api/http_api_client.dart
  lib/core/theme/tokens.dart, theme.dart
  lib/shared/async_view.dart      loading / error / empty / ready switch
  lib/shared/experimental_badge.dart
  lib/features/auth/              sign-in screen, session provider
  lib/features/business/          list, demo bootstrap, selected business
  lib/features/home/              cash position, cash flow, categories
  lib/features/forecast/          band chart, horizon selector
  lib/features/alerts/            list, detail, acknowledge
  lib/features/transactions/      paged list
  lib/features/settings/          reserve, switch business, sign out
  test/                           mirrors lib/, with fake_api_client.dart
.github/workflows/ci.yml          add a mobile job
```

---

### Task 1: Scaffold, strict analysis, CI

**Files:** Create `mobile/` (via `flutter create --platforms=android,web`), `mobile/analysis_options.yaml`, `mobile/env.example.json`; Modify `.gitignore` (add `mobile/env.json`), `.github/workflows/ci.yml`.

**Interfaces:** Produces `AppConfig` in `lib/core/config.dart`: `const AppConfig({required String apiBaseUrl, required String supabaseUrl, required String supabaseAnonKey})` with `factory AppConfig.fromEnvironment()` that reads `String.fromEnvironment` and throws `StateError` naming the missing key (never the value).

- [ ] **Step 1: Write the failing test** `test/core/config_test.dart`: `AppConfig.fromEnvironment` with no defines throws `StateError` whose message contains `API_BASE_URL`.
- [ ] **Step 2: Run it** `flutter test test/core/config_test.dart`. Expected: FAIL (file missing).
- [ ] **Step 3: Scaffold and implement** `AppConfig`. App id: owner decision (below); use `com.example.smecashflow` as a placeholder until answered. Turn on the three strict flags and the `flutter_lints` set.
- [ ] **Step 4: Run** `flutter analyze` and `flutter test`. Expected: no issues, PASS.
- [ ] **Step 5: CI.** Add a `mobile` job: checkout, Flutter setup action (pin to a full commit SHA and a Flutter version after checking the action's current release), `flutter pub get`, `flutter analyze`, `flutter test`, run only when `mobile/**` changes. Existing Go job untouched.
- [ ] **Step 6: Commit** `chore(mobile): scaffold flutter app with strict analysis`.

### Task 2: Design tokens and theme (owner approval gate)

**Files:** Create `lib/core/theme/tokens.dart`, `theme.dart`, `test/core/theme_test.dart`.

**Interfaces:** Produces `AppTokens` (4 to 6 named colors, display and body font families, type scale, spacing scale on an 8dp grid) and `ThemeData buildTheme(AppTokens)`.

- [ ] **Step 1: Read the prototype's brand** (`src/index.css`, `BrandMonogram.tsx`, `src/assets/images`) and write a one-page token proposal into `mobile/README.md`: the palette, two typefaces (bundled or system; prefer system or bundled fonts so the app never fetches fonts at runtime), the type scale, and ONE signature element. It must come from a Nigerian SME cash-flow product, not a default fintech teal and not an AI-template look. **Stop here for owner approval of the proposal.**
- [ ] **Step 2: Write the failing test.** Every text/background color pair used by the theme meets contrast 4.5:1 (compute with a small helper in the test); spacing values are multiples of 8 (4 allowed for hairlines, named).
- [ ] **Step 3: Implement** `AppTokens` and `buildTheme` with hover/focus/pressed/disabled states for buttons and inputs. Light theme only for M6 (MY CALL; dark later).
- [ ] **Step 4: Run** analyze and tests; **Step 5: Commit** `feat(mobile): add design tokens and theme`.

### Task 3: Money, dates, API client

**Files:** Create `lib/core/money.dart`, `lib/core/dates.dart`, `lib/core/api/api_client.dart`, `http_api_client.dart`, `test/core/money_test.dart`, `dates_test.dart`, `api_client_test.dart`, `test/fake_api_client.dart`.

**Interfaces:**
- `String formatNaira(int kobo)`: `0 -> "₦0.00"`, `5 -> "₦0.05"`, `-50000 -> "-₦500.00"`, `10000000000000 -> "₦100,000,000,000.00"`, `-1 -> "-₦0.01"`. Integer arithmetic only.
- `DateTime parseApiDay(String value)` (accepts `YYYY-MM-DD` and RFC 3339, returns UTC date); `String formatDay(DateTime)` like `3 Nov 2026`.
- `typedef Json = Map<String, Object?>`.
- `abstract interface class ApiClient { Future<Json> get(String path, {Map<String, String> query = const {}}); Future<Json> post(String path, {Json? body}); Future<Json> patch(String path, {required Json body}); }` Each returns the envelope's `data` object.
- `class ApiException implements Exception { final int status; final String code; final String message; final String? requestId; final Duration? retryAfter; final Json? details; bool get isUnauthorized; bool get isForbidden; bool get isNotFound; bool get isRateLimited; }`, plus `class NetworkException implements Exception` for no connection or timeout.
- `HttpApiClient({required AppConfig config, required Future<String?> Function() accessToken, Duration timeout = const Duration(seconds: 75), void Function()? onSlow})`: `onSlow` fires once if a call takes over 4s (drives the "Waking the server" message).

- [ ] **Step 1: Failing tests.** `formatNaira` table above; `parseApiDay` for both formats; `HttpApiClient` against a local `http` mock handler: success unwraps `data`; the error envelope `{"error":{"code","message","details","request_id"}}` becomes `ApiException` with fields; `Retry-After: 7` becomes `retryAfter` 7s; a non-JSON 502 body becomes `ApiException(status: 502, code: "unavailable")` without echoing the body; a timeout becomes `NetworkException`; the `Authorization: Bearer` header is sent and the token never appears in any exception `toString()`.
- [ ] **Step 2: Run, expect FAIL.** **Step 3: Implement** the files above. **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `feat(mobile): add money formatting and api client`.

### Task 4: Auth and app shell

**Files:** Create `lib/features/auth/*`, `lib/shared/async_view.dart`, `lib/app.dart` (bottom navigation: Home, Forecast, Alerts, Transactions, Settings), `test/features/auth/*`.

**Interfaces:** Consumes `ApiClient`. Produces `sessionProvider` (signed out, signed in with user id), `accessTokenProvider`, `AsyncView<T>({required AsyncValue<T> value, required Widget Function(T) ready, bool Function(T)? isEmpty, Widget? empty, VoidCallback? onRetry})` used by every later screen.

- [ ] **Step 1: Failing widget tests.** Sign-in screen: empty fields show field errors, a wrong password shows "Email or password is wrong. Try again." with no detail from the server; the button is disabled while signing in; a 401 from `/me` after sign-in returns the app to the sign-in screen with "Your session ended. Sign in again."; `AsyncView` shows loading, error with Retry, empty, and ready; after 4s of loading it shows "Waking the server. This can take up to a minute."
- [ ] **Step 2: Run, expect FAIL.** **Step 3: Implement** with `supabase_flutter`; verify session storage per the package table and override with secure storage if needed. On 401 try one session refresh, then sign out (Review Focus 3).
- [ ] **Step 4: Run, expect PASS.** **Step 5: Commit** `feat(mobile): add sign-in and app shell`.

### Task 5: Business bootstrap and selection

**Files:** Create `lib/features/business/*`, `test/features/business/*`.

**Interfaces:** Produces `Business({required String id, required String name, required String currency, required int operatingReserveKobo, required bool isDemo})`, `selectedBusinessProvider` (held in memory only, no persistence; MY CALL: defaults to the first business in the list and is switchable in Settings), `businessesProvider` (`GET /businesses`), `createDemoBusiness()` (`POST /demo/business`, accepts 200 and 201).

- [ ] **Step 1: Failing tests.** No businesses: shows the empty state "No business yet" with the action "Try the demo business" that calls `createDemoBusiness`; 422 (cap of 10) shows "You have reached the limit of 10 businesses."; 429 shows "Try again in N seconds" from `retryAfter`; one or more businesses go straight to Home.
- [ ] **Step 2 to 4:** run to fail, implement, run to pass. **Step 5: Commit** `feat(mobile): add business selection and demo bootstrap`.

### Task 6: Home, part 1: cash position and alert banner

**Files:** Create `lib/features/home/home_screen.dart`, `cash_position_card.dart`, `lib/shared/chart_summary.dart`, tests.

**Interfaces:** Consumes `GET /charts/cash-position?days=90` and `GET /alerts`. Produces `CashPosition({required String state, required List<DayBalance> points})` with `DayBalance({required DateTime day, required int balanceKobo})`.

- [ ] **Step 1: Failing widget tests** for `state: ok` (shows latest balance via `formatNaira` and a line chart whose `Semantics.label` states the latest balance and the date range), `state: empty` (invites "Try the demo business"), error with Retry, and a banner when an open alert exists ("Your balance could fall below your reserve on 3 Nov 2026." taken from the alert's `summary` field verbatim, tap opens Alerts).
- [ ] **Step 2 to 4:** fail, implement, pass. Chart y values convert kobo to double only in `plotValue(int kobo)`.
- [ ] **Step 5: Commit** `feat(mobile): add home cash position and alert banner`.

### Task 7: Home, part 2: cash flow and categories

**Files:** Create `lib/features/home/cash_flow_section.dart`, `categories_section.dart`, tests.

**Interfaces:** Consumes `GET /charts/cash-flow?period=week&periods=12` and `GET /charts/categories?days=30&direction=out`. Shares in basis points render as percent with integer math (`4250 -> "42.5%"`; test it, including the rolled-up `other` item).

- [ ] **Step 1 to 4:** tests for ok, empty and error in each section, a 6-category plus `other` list that fits at 360 dp, and a category name of 80 characters that ellipsizes. Implement, run, pass.
- [ ] **Step 5: Commit** `feat(mobile): add cash flow and category sections`.

### Task 8: Forecast screen

**Files:** Create `lib/features/forecast/*`, tests.

**Interfaces:** Consumes `GET /charts/forecast?horizon_days=H` (H in 7, 14, 30, 90). Produces `ForecastChart` view model with `asOf`, `staleDays`, `reserveKobo`, `firstBreachDay?`, `actual`, `forecast` (`day`, `lowerKobo`, `medianKobo`, `upperKobo`).

- [ ] **Step 1: Failing tests.** `ok`: `ExperimentalBadge` is always present (assert it cannot be removed by a parameter), band drawn between lower and upper with the median line and a reserve line; `stale_days: 3` shows "Forecast is 3 days old"; `first_breach_day` shows a sentence, null shows none; `no_forecast` shows "No forecast yet" with a "Create forecast" action that calls `POST /forecasts` for the same horizon, then reloads; 422 from that call shows the server's reason in plain words ("Not enough recent activity yet: needs 8 weeks of data."); 403 for a viewer disables the action with the reason; horizon selector offers exactly 7, 14, 30, 90.
- [ ] **Step 2 to 4:** fail, implement, pass. Confirm the band API in the pinned `fl_chart` before using it.
- [ ] **Step 5: Commit** `feat(mobile): add forecast screen with uncertainty band`.

### Task 9: Alerts screen

**Files:** Create `lib/features/alerts/*`, tests.

**Interfaces:** Consumes `GET /alerts` and `POST /alerts/{id}/ack` with body `{"expected_severity": <alert.severity>}`. Produces `Alert` model with every field in `docs/API_ALERTS_CHARTS.md` plus `acknowledged_severity` (once the alert change ships).

- [ ] **Step 1: Failing tests.** List shows severity, summary and status; empty state "No alerts. We will tell you if your balance could fall below your reserve."; Acknowledge sends the severity the user saw; a 409 `severity_changed` re-renders the alert from `details` and shows "This alert got worse since you opened it. Review it and acknowledge again."; a 409 `conflict` (resolved) refreshes the list; viewer sees the button disabled with a reason and a 403 renders as a message; repeating Acknowledge on an acknowledged alert is not offered.
- [ ] **Step 2 to 4:** fail, implement, pass. **Step 5: Commit** `feat(mobile): add alerts list and acknowledge`.

### Task 10: Transactions screen

**Files:** Create `lib/features/transactions/*`, tests.

**Interfaces:** Consumes `GET /transactions?limit=50&cursor=...`; response `items` plus `next_cursor` (confirm the exact field names against `internal/ledger/handlers.go` before writing the model). Amounts are signed kobo, newest first.

- [ ] **Step 1: Failing tests.** First page renders; reaching the end loads the next page with the cursor; a failed page-2 load keeps page 1 and shows a Retry row; empty state; outflows show with a minus sign and a non-color cue (not red alone); a 120-character narration ellipsizes at 360 dp and text scale 2.0.
- [ ] **Step 2 to 4:** fail, implement, pass. **Step 5: Commit** `feat(mobile): add paged transactions list`.

### Task 11: Settings

**Files:** Create `lib/features/settings/*`, tests.

**Interfaces:** Consumes `PATCH /businesses/{id}` with `{"operating_reserve_kobo": int}` (0 to 10000000000000), `GET /businesses`. Input is entered in naira and converted to kobo with integer parsing (`"1500.50" -> 150050`; reject more than 2 decimals, negatives, letters, empty).

- [ ] **Step 1: Failing tests.** Parse table above; a viewer or accountant gets the field disabled with "Only owners and admins can change this"; 422 shows the field error; success updates the Home alert evaluation on next load; business switcher lists businesses; Sign out clears the session and returns to sign-in.
- [ ] **Step 2 to 4:** fail, implement, pass. **Step 5: Commit** `feat(mobile): add settings with reserve and sign out`.

### Task 12: Device run, docs, review

**Files:** Modify `mobile/README.md` (run, build, env file), `PROJECT_STATUS.md`, `TODO.md`, `CHANGELOG.md`, `PROJECT_CONTEXT.md` (pinned versions).

- [ ] **Step 1: Run the full suite** `flutter analyze && flutter test`. Expected: clean.
- [ ] **Step 2: Web layout check** with `flutter run -d web-server` in the Mobile Preview extension at 360, 412 and 768 wide.
- [ ] **Step 3: Real Android run** on an emulator or USB device against the live Render URL: sign in, demo business, every screen, acknowledge an alert, edit the reserve, sign out. Walk Review Focus 1 to 5 by hand. Write the results into `PROJECT_STATUS.md` marked as owner or agent observed.
- [ ] **Step 4: Release APK** `flutter build apk --release`; sideload test; confirm no log line contains a token (`adb logcat`).
- [ ] **Step 5: Reviewer pass** (Sonnet reviewer agent, not Opus, per the owner rule): hostile review plus a security pass focused on token storage, logging, deep links (none expected), and error text. Log confirmed findings in `docs/SECURITY_LOG.md`, fix test first.
- [ ] **Step 6: Commit** `docs(mobile): record m6 verification and review`.

---

## Owner decisions needed

1. Approve the package table (or ask for fewer: drop `flutter_riverpod` and use `FutureBuilder`).
2. Android application id and app name (placeholder `com.example.smecashflow`; it cannot change cleanly after a Play release).
3. Empty-state action: the app has no CSV import in M6, so the only invited action is "Try the demo business". Add import-from-phone to M6, or accept that real data enters through the API until a later milestone?
4. Token proposal in Task 2 (a hard gate).
5. Install the toolchain (Prerequisite 2).

## Non-goals (M6)

iOS, push notifications, offline caching or queued writes (offline shows an error with Retry), CSV import, connections and Mono, members and invites, the forecast accuracy chart, the chatbot, scenario simulator, invoices, dark theme, store release.

## Not verified

Current Flutter stable and every package version; `supabase_flutter` default session storage; `fl_chart` band API; whether the Mobile Preview extension renders the web build as expected; the exact transaction list field names; real device behavior of anything above. All unverified until the matching task.

## Self-review

- Spec coverage: every roadmap M6 item (sign in, demo business, dashboard, forecast with band, transactions, alerts, secure token, states, offline retry, no client math, tests per state, device run) maps to a task. Settings and business selection are added because the reserve and multiple businesses need them.
- Type consistency: `ApiClient`, `ApiException`, `Json`, `AsyncView` and `formatNaira` are defined in Tasks 3 and 4 and used under those names after.
- Dependency: Task 9 requires the alert change; if that slips, Task 9 can send `{}` and add `expected_severity` later, MY CALL.
- Proportion: the plan decides names, signatures, values and tests and leaves widget bodies to the implementer.
