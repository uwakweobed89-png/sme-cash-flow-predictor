# Security log

## 2026-10-09: database URL could reach logs (M0 final review)
- Finding 1 (Important): db.Connect wrapped the pgx ParseConfig error with %w. pgx redacts passwords on a best-effort basis only, and main printed the error twice, so a malformed Neon URL could persist a password in Render logs. In local probes pgx did redact (`xxxxx`), so no echoing input was found; the risk is from relying on a third party.
- Finding 2: Config held DatabaseURL as a plain string; LogValue covered slog only, so %v, %+v, %#v printed it.
- Fix: Connect returns a fixed message and drops the parse error. Config implements String and GoString returning a redacted form. Tests: TestConnectParseErrorDoesNotEchoPassword, TestConfigFormattingNeverContainsDatabaseURL (the latter was RED first).
- Would a standing rule have prevented it? Not as written. Proposed rule: types holding secrets must implement redacting String, GoString and LogValue; never surface a wrapped third-party parse error that may echo its input (connection strings, tokens, URLs).
