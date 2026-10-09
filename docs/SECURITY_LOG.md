# Security log

## 2026-10-09: database URL could reach logs (M0 final review)
- Finding 1 (Important): db.Connect wrapped the pgx ParseConfig error with %w. pgx redacts passwords on a best-effort basis only, and main printed the error twice, so a malformed Neon URL could persist a password in Render logs. In local probes pgx did redact (`xxxxx`), so no echoing input was found; the risk is from relying on a third party.
- Finding 2: Config held DatabaseURL as a plain string; LogValue covered slog only, so %v, %+v, %#v printed it.
- Fix: Connect returns a fixed message and drops the parse error. Config implements String and GoString returning a redacted form. Tests: TestConnectParseErrorDoesNotEchoPassword, TestConfigFormattingNeverContainsDatabaseURL (the latter was RED first).
- Would a standing rule have prevented it? Not as written. Proposed rule: types holding secrets must implement redacting String, GoString and LogValue; never surface a wrapped third-party parse error that may echo its input (connection strings, tokens, URLs).

## 2026-10-09: audit_events append-only guard is not tamper-proof (M1 Task 1 review)
- Finding (Important): migrations/00001_core_identity.sql blocks UPDATE, DELETE and TRUNCATE on audit_events with triggers only. Today the guard is trigger-level and is NOT tamper-proof against the owner role. The table owner can DROP TRIGGER or ALTER TABLE ... DISABLE TRIGGER, and a superuser can set session_replication_role = replica to skip ordinary triggers. If the API connects with the same role that runs migrations (likely with a single Neon or Supabase DSN), the app can bypass the guard.
- Root cause: enforcement lives in objects the connecting role owns; no separation between the migration role and the runtime role.
- Mitigation plan (open, tracked in TODO.md): create a least-privilege runtime role with GRANT SELECT, INSERT on audit_events and no ownership, plus REVOKE UPDATE, DELETE, TRUNCATE as defence in depth; run migrations as a different owner role; consider ALTER TABLE audit_events ENABLE ALWAYS TRIGGER so triggers survive session_replication_role = replica. Migration SQL not changed yet.
- Would a standing rule have prevented it? Yes. Proposed rule: the runtime database role must never own tables or run migrations; integrity guarantees (append-only, immutability) must be enforced with privileges, not only triggers, and the doc must say who can bypass them.
