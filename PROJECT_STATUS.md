# Project Status

Last updated: 2026-10-08

## State
Planning complete, no application code yet. Repo created with the architecture doc and handoff files.

## Decisions (2026-10-08)
- MVP uses the reduced free-tier stack (see `PROJECT_CONTEXT.md` and architecture section 14.1).
- Neon kept (owner's choice) even though Supabase Postgres could replace it.
- Redis and TimescaleDB deferred, not dropped.
- Mono sandbox plus Render free tier confirmed as the starting point.
- AI lanes decided: Lane 3 charts in MVP, Lane 2 chatbot in Phase 2 (called from Go, demo data only), Lane 1 ML later in one shared Python service (architecture section 19).
- Architecture doc fixes applied: job lease and reaper, UUID ids, removed the stray chat section.

## Testing status
Nothing built, nothing tested.

## Unverified
- Whether Mono will approve a forecasting app for live data.
- Mono sandbox coverage of business-account transaction data.
- Current Render and Neon free-tier limits at deploy time.

- Which LLM provider to use for the Phase 2 chatbot. Gemini's free tier states inputs are used to improve Google's products (checked 2026-10-08); Groq and OpenRouter have free tiers but their data terms were not verified.

## Next action
1. Owner shares the Google AI Studio prototype; review it against the architecture checklist (keep UI
   and flows, discard its data layer and business logic).
2. Write the vertical-slice plan (auth, Mono sandbox sync, normalized transactions, dashboard, baseline
   forecast, low-balance alert) and get owner approval before any code.
