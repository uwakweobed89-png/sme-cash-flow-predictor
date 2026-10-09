# Project Status

Last updated: 2026-10-08

## State
M0 done (pending reviewer pass): Go API skeleton with config validation, /healthz, /readyz, pgx pool, CI workflow. Next is M1.

## Decisions (2026-10-08)
- MVP uses the reduced free-tier stack (see `PROJECT_CONTEXT.md` and architecture section 14.1).
- Neon kept (owner's choice) even though Supabase Postgres could replace it.
- Redis and TimescaleDB deferred, not dropped.
- Mono sandbox plus Render free tier confirmed as the starting point.
- AI lanes decided: Lane 3 charts in MVP, Lane 2 chatbot in Phase 2 (called from Go, demo data only), Lane 1 ML later in one shared Python service (architecture section 19).
- Architecture doc fixes applied: job lease and reaper, UUID ids, removed the stray chat section.

## Testing status
go vet, build and test pass locally (Docker-backed db test). Entry point verified by hand: missing config exits 1 naming DATABASE_URL and SUPABASE_URL; unreachable DB exits 1 within the 5s connect bound; against a local Postgres container /healthz is ok, /readyz ready, then 503 after the DB stops. CI workflow YAML parses but has never run on GitHub. NOT verified: Neon (pooled endpoint prepared-statement behaviour; if /readyz fails there, fix in M1, likely QueryExecMode).

## Unverified
- Whether Mono will approve a forecasting app for live data.
- Mono sandbox coverage of business-account transaction data.
- Current Render and Neon free-tier limits at deploy time.

- Which LLM provider to use for the Phase 2 chatbot. Gemini's free tier states inputs are used to improve Google's products (checked 2026-10-08); Groq and OpenRouter have free tiers but their data terms were not verified.

## Prototype review (2026-10-08)
The AI Studio export is a React/Vite web prototype with hardcoded charts, an in-memory Express server, no real auth, and a demo-only forecast engine (has a use-before-declare bug at line 197). Keep: screen flows, product ideas, brand art, chart intent, Lane 2 prompts. Discard: data layer and forecast engine. Not run; UI only partially read.

## Plans written (2026-10-08, awaiting owner review)
- `docs/superpowers/plans/2026-10-08-m0-skeleton.md` and `...-m1-identity-businesses-authz.md`. Code in them is uncompiled (Go not installed yet); each third-party API is flagged for a `go doc` check.
- M1 proposes three member-change invariants beyond the architecture matrix (owner-only owner changes, no self role change, last owner protected). Needs owner approval. It also needs the Supabase signing-key type (asymmetric vs legacy HS256).
- Platforms wanted: Android and iOS. Android first.
- Installed VS Code extension Mobile Preview (lirobi.phone-preview 3.1.10) can frame the Flutter web build for layout checks; not a replacement for native testing.

## Next action
0. M0 done. Next: reviewer pass on the M0 diff, then M1 (identity, businesses, authz).
1. Done: AI Studio prototype reviewed.
2. Owner reviews the roadmap and the M0 and M1 plans, picks an execution method (subagent-driven or native), approves installing Go, and provides a Supabase project.
