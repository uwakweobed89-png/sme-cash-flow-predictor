# Prototype parity roadmap (draft for owner review, 2026-11-03)

Goal (owner, 2026-11-03): the app matches the prototype video (`docs/design/prototype-video-walkthrough.md`), and the prototype's extra features get a real backend: alert settings and push, Simulate, invoices and receivables, AI (Sparky chat and weekly digest). Nothing in this file is built yet. Each milestone below gets its own detailed plan and an owner review before code, as M0 to M6 did.

## Order and why

| # | Milestone | Depends on | Size | Owner input needed |
|---|---|---|---|---|
| M7 | Design rework on real data (app only) | nothing new | large, about 10 commits | answer 3 questions below |
| M8 | Alert settings and push | M7 shell | medium | Firebase project, a Render worker decision |
| M9 | Scheduled items, then Simulate | M7 | medium to large | go-ahead on the forecast change |
| M10 | Invoices and receivables | M9 scheduled items | large | what "factoring" is allowed to mean |
| M11 | AI: Sparky chat and weekly digest | M7, M9, M10 for good data | large | LLM provider and data terms |

M7 first because every later feature needs the new shell (tabs, header card, sheets, chips) to plug into, and because it needs no backend change. M9 puts "scheduled items" before Simulate on purpose: the calendar's scheduled dots, the "Scheduled Payroll" chip and Simulate's what-ifs all need the same concept, and TODO.md already lists "apply known scheduled items explicitly". M10 follows because overdue invoices are a kind of scheduled inflow. M11 is last because the AI should explain deterministic numbers (Lane 2: it never changes them) and those numbers must exist first.

## M7: design rework on real data (app only)

Replace the five-tab shell with the prototype's: Home, Forecast, Simulate, Alerts, More. Simulate shows an honest placeholder until M9 ("Coming soon", no fake scenarios). What changes, one commit each, tests first:

1. Tokens and surfaces: add purple, amber and the soft surface style; chips, toggles, bottom sheet and modal shells in the prototype's style.
2. Shell: yellow pill tab bar with an alert count badge; floating "Top" button; header card (business name, bell with open count, gear to More).
3. Forecast tab: runway banner, KPI tiles, Trajectory/Calendar toggle, forecast horizon card with day card, Today/Dip/End markers and the scrubber; horizons 7, 14, 30, 90 (the server does not offer 60).
4. Calendar view: 7-column day tiles from the forecast's median balance and net, filters (all, below reserve, inflow days), counts.
5. Alerts tab: reserve sentinel card with the rule note, All/Active filter, alert rows, detail sheet (date, projected balance, reserve shortfall, linked run id). No root causes, no AI explanation, no factoring action.
6. More menu: grouped list (Business settings, Transactions, Sign out first; other rows appear when their feature lands).
7. Home tab: what the prototype never showed. Proposed: the current cash position, flow and category sections inside the new look. Owner to confirm.
8. Verification: widget tests per screen, a mutation check on each rule, a read of the result in Edge, then a reviewer pass (Sonnet).

Questions for you before M7 starts (one at a time):
- Home content: keep the current Home sections in the new look? (proposed)
- Header: the prototype shows a user name and avatar and a plan chip; we have no profile API. Show only the business name and an initial? (proposed)
- Money labels: "Projected Inflows/Outflows" need a forecast split we do not have. Show last week's actual in and out, clearly labelled? (proposed)

## M8: alert settings and push

Backend: `alert_settings` per user and business (threshold override, lead time 7/14/30/60 days, severities, chime and haptic flags), `device_tokens` (user, platform, token, last seen), a push sender in the worker that fires when an alert opens or escalates, an audit row per send, retention for tokens. Roles matrix to write before building (who may change settings: the user for themselves; viewers read-only on business-wide thresholds). Rate limit on token registration and on any test-push route (a paid-API-adjacent surface). App: Sentinel settings screen (the prototype's modal, with permission state), permission request flow, a test push, a history list from real sends.
Risks to settle first:
- **The Render free tier sleeps after 15 idle minutes and the in-process worker sleeps with it**, so "alerts while the app is minimized" would only fire while the server is awake. TODO.md already lists this. It needs a decision (external pinger, a paid plan, or a scheduler outside Render) before push is promised to users.
- Needs a Firebase project (free) and an FCM credential held only as a Render environment variable. This touches secrets and production data: flagged per standing rules, nothing happens without your go-ahead.
- Web push is out of scope; Android first (iOS later needs Apple's setup).
- The prototype's "$ thresholds" must be naira.

## M9: scheduled items, then Simulate

Scheduled items first: known recurring commitments (payroll, rent) that the forecast applies explicitly instead of leaving them in the residuals (open item in TODO.md; touches `internal/forecast`, so it needs a backtest and the "does not beat predict-zero" honesty check). Then scenarios: `scenarios` (type hire, payment delay, capex, revenue change; amounts in kobo; impact day) and a pure Go engine that applies a scenario to the stored forecast points to produce an alternate curve and a low point, never touching transactions (the prototype's stated invariant, which becomes a test). Roles: owner, admin and accountant create; viewers read. App: Simulate tab and the New Scenario sheet. The prototype's plain-English parser is AI and belongs to M11.

## M10: invoices and receivables

New tables: invoices (customer, amount in kobo, issue date, due date, status open, paid, overdue, void), links to the ledger when paid, expected inflows fed to the forecast as scheduled items. Routes with the usual authz, ownership checks, pagination and rate limits. App: Invoices and Receivables screen, status chips, overdue exposure. **Factoring is not built**: an offer such as "85% advance, +₦27,200" is a financial product and a recommendation, and the app must not present invented offers as advice. If you want a factoring feature it needs a real partner and legal review, as a separate decision.

## M11: AI (Sparky chat and weekly digest)

Rules that already apply: the earlier decision was that the chatbot is called from Go, uses demo data only at first, and explains deterministic numbers without changing them. Needs from you: an LLM provider chosen after reading its data terms (open item; Gemini's free tier states inputs are used to improve Google products, checked 2026-10-08). Needs from me: a key held only server-side, a per-user and per-business rate limit and a daily spend cap (it is a paid API), a prompt-injection review (transaction narrations are attacker-controlled text), output labelled as AI and experimental, no invented confidence scores (the prototype's "98% Strategic Conviction" will not be shown), and the digest generated from stored numbers. The prototype's emoji-heavy persona is a copy and tone question for you.

## What I will not copy from the prototype
Dollar signs, swapped Sentinel tab content, a blank page after closing the AI sheet, invented root causes, factoring offers, a confidence percentage, a "Live" label on an account the app cannot prove is live, and the dev switcher and phone frame.

## Standing process for every milestone
Plan, owner review, test first, mutation checks on the important rules, full `go vet`, `go build`, `go test` and `flutter analyze`, `flutter test`, a Sonnet reviewer pass, security log entries for confirmed findings, status files updated, owner go-ahead before any push or merge. Docker Desktop must be running for Go tests.
