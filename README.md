# SME Cash Flow Predictor

AI-powered cash flow forecasting for Nigerian small businesses. Flutter app, Go backend, Neon Postgres,
Supabase Auth. Early planning stage; see `docs/MASTER_ARCHITECTURE.md` and `PROJECT_STATUS.md`.

## Run locally
Needs Go 1.27 and Docker (for the DB tests).

```bash
cp .env.example .env   # fill in DATABASE_URL and SUPABASE_URL, never commit .env
go vet ./... && go build ./... && go test ./...
DATABASE_URL='...' SUPABASE_URL='https://x.supabase.co' go run ./cmd/api
curl -s localhost:8080/healthz ; curl -s localhost:8080/readyz
```
The API does not read `.env` itself; export the variables in your shell. A missing `DATABASE_URL` or `SUPABASE_URL` exits with code 1 and a message naming it. If `DATABASE_URL` is a Neon pooled endpoint (host contains `-pooler`), also set `MIGRATE_DATABASE_URL` to the direct endpoint, or migrations fail with "prepared statement name is already in use".
