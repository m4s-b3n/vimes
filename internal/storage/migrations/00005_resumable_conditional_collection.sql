-- +goose Up
-- Conditional-request validators and last bodies. Collector-only: never grant
-- this table to the reporting role. Rows expire with the configured retention.
CREATE TABLE github_response_cache (
    organization text NOT NULL,
    url text NOT NULL,
    etag text NOT NULL,
    link text NOT NULL DEFAULT '',
    body bytea NOT NULL,
    validated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization, url)
);
CREATE INDEX github_response_cache_validated ON github_response_cache (validated_at);

CREATE OR REPLACE VIEW vimes_collection_health AS
SELECT id, organization, started_at, finished_at, state,
       extract(epoch FROM finished_at - started_at)::double precision AS duration_seconds,
       (SELECT sum(pages) FROM jsonb_to_recordset(report->'coverage') AS c(pages integer)) AS endpoint_pages,
       (SELECT min(remaining) FROM jsonb_to_recordset(report->'coverage') AS c(remaining integer)) AS min_rate_remaining,
       (report->>'requests')::integer AS requests,
       (report->>'conditional_hits')::integer AS conditional_hits,
       (report->>'carried_forward')::integer AS carried_forward,
       (report->>'max_rss_bytes')::bigint AS max_rss_bytes,
       (report->>'cpu_seconds')::double precision AS cpu_seconds,
       (report->>'database_bytes')::bigint AS database_bytes,
       report->>'config_digest' AS config_digest
FROM insight_observations;

CREATE OR REPLACE VIEW vimes_compliance AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at,
       r.repository, r.branch, r.result->>'status' AS status, r.result->>'reason' AS reason,
       r.active_rules, r.visible_rulesets, r.actions_enabled,
       COALESCE(r.observed_at, s.finished_at) AS evidence_observed_at,
       COALESCE(r.carried_forward, false) AS carried_forward
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'repositories')
    AS r(repository text, branch text, result jsonb, active_rules integer, visible_rulesets integer,
         actions_enabled boolean, observed_at timestamptz, carried_forward boolean);

-- +goose Down
DROP TABLE github_response_cache;
DROP VIEW vimes_compliance;
CREATE VIEW vimes_compliance AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at,
       r.repository, r.branch, r.result->>'status' AS status, r.result->>'reason' AS reason,
       r.active_rules, r.visible_rulesets, r.actions_enabled
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'repositories')
    AS r(repository text, branch text, result jsonb, active_rules integer, visible_rulesets integer, actions_enabled boolean);
DROP VIEW vimes_collection_health;
CREATE VIEW vimes_collection_health AS
SELECT id, organization, started_at, finished_at, state,
       extract(epoch FROM finished_at - started_at)::double precision AS duration_seconds,
       (SELECT sum(pages) FROM jsonb_to_recordset(report->'coverage') AS c(pages integer)) AS endpoint_pages,
       (SELECT min(remaining) FROM jsonb_to_recordset(report->'coverage') AS c(remaining integer)) AS min_rate_remaining,
       (report->>'requests')::integer AS requests
FROM insight_observations;
