-- +goose Up
CREATE TABLE insight_observations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization text NOT NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    state text NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'partial', 'complete', 'failed')),
    report jsonb
);
CREATE INDEX insight_observations_org_started ON insight_observations (organization, started_at DESC, id DESC);
CREATE INDEX insight_observations_started ON insight_observations (started_at);

CREATE VIEW vimes_collection_health AS
SELECT id, organization, started_at, finished_at, state,
       extract(epoch FROM finished_at - started_at)::double precision AS duration_seconds,
       (SELECT sum(pages) FROM jsonb_to_recordset(report->'coverage') AS c(pages integer)) AS endpoint_pages,
       (SELECT min(remaining) FROM jsonb_to_recordset(report->'coverage') AS c(remaining integer)) AS min_rate_remaining
FROM insight_observations;

CREATE VIEW vimes_endpoint_coverage AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at, c.*
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'coverage') AS c(scope text, source text, status text, pages integer, remaining integer);

CREATE VIEW vimes_compliance AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at,
       r.repository, r.branch, r.result->>'status' AS status, r.result->>'reason' AS reason,
       r.active_rules, r.visible_rulesets, r.actions_enabled
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'repositories')
    AS r(repository text, branch text, result jsonb, active_rules integer, visible_rulesets integer, actions_enabled boolean);

CREATE VIEW vimes_runners AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at, r.*
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'runners') AS r(scope text, id bigint, name text, os text, status text, busy boolean);

CREATE VIEW vimes_runner_groups AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at, g.*
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'groups')
    AS g(id bigint, name text, visibility text, runners integer, repositories integer);

CREATE VIEW vimes_actions_jobs AS
SELECT s.id AS observation_id, s.organization, s.finished_at AS observed_at, j.*,
       CASE WHEN j.started_at >= j.created_at THEN extract(epoch FROM j.started_at - j.created_at)::double precision END AS wait_seconds,
       CASE WHEN j.completed_at >= j.started_at THEN extract(epoch FROM j.completed_at - j.started_at)::double precision END AS duration_seconds
FROM insight_observations s
CROSS JOIN LATERAL jsonb_to_recordset(s.report->'jobs')
    AS j(repository text, id bigint, run_id bigint, run_attempt integer, workflow_name text,
         name text, status text, conclusion text, created_at timestamptz, started_at timestamptz,
         completed_at timestamptz, runner_name text, link text);

-- +goose Down
DROP VIEW vimes_actions_jobs, vimes_runner_groups, vimes_runners, vimes_compliance, vimes_endpoint_coverage, vimes_collection_health;
DROP TABLE insight_observations;
