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

## Prototype review (2026-10-08)
The AI Studio export is a React/Vite web prototype with hardcoded charts, an in-memory Express server, no real auth, and a demo-only forecast engine (has a use-before-declare bug at line 197). Keep: screen flows, product ideas, brand art, chart intent, Lane 2 prompts. Discard: data layer and forecast engine. Not run; UI only partially read.

## Next action
1. Done: AI Studio prototype reviewed.
2. Owner approves `docs/superpowers/plans/2026-10-08-vertical-slice-roadmap.md` (written, awaiting review); then write the detailed M0/M1 plan.
