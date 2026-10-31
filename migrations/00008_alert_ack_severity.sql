-- migrations/00008_alert_ack_severity.sql
-- +goose Up
-- The severity the acknowledger saw. A refresh reopens an acknowledged alert only when the new severity is
-- above this one, so warning and critical flapping cannot keep re-alerting someone who already looked.
ALTER TABLE alerts ADD COLUMN acknowledged_severity text CHECK (acknowledged_severity IN ('warning', 'critical'));

-- Existing acknowledgements (including ones on alerts since resolved) were made at the stored severity.
UPDATE alerts SET acknowledged_severity = severity WHERE acknowledged_by IS NOT NULL;

ALTER TABLE alerts ADD CONSTRAINT alerts_ack_severity_set
    CHECK (status <> 'acknowledged' OR acknowledged_severity IS NOT NULL);

-- +goose Down
ALTER TABLE alerts DROP CONSTRAINT alerts_ack_severity_set;
ALTER TABLE alerts DROP COLUMN acknowledged_severity;
