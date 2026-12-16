-- +goose Up
CREATE TABLE insight_observations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization text NOT NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    state text NOT NULL DEFAULT 'running' CHECK (
        state IN ('running', 'partial', 'complete', 'failed')
    ),
    report jsonb
);
CREATE INDEX insight_observations_org_started ON insight_observations (
    organization, started_at DESC, id DESC
);
CREATE INDEX insight_observations_started ON insight_observations (started_at);

CREATE VIEW vimes_collection_health AS
SELECT
    i.id,
    i.organization,
    i.started_at,
    i.finished_at,
    i.state,
    extract(EPOCH FROM i.finished_at - i.started_at)::double precision
        AS duration_seconds,
    (
        SELECT sum(c.pages)
        FROM jsonb_to_recordset(i.report -> 'coverage') AS c (pages integer)
    )
        AS endpoint_pages,
    (
        SELECT min(c.remaining)
        FROM jsonb_to_recordset(i.report -> 'coverage') AS c (remaining integer)
    )
        AS min_rate_remaining
FROM insight_observations AS i;

CREATE VIEW vimes_endpoint_coverage AS
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    c.scope,
    c.source,
    c.status,
    c.pages,
    c.remaining
FROM insight_observations AS s
CROSS JOIN LATERAL jsonb_to_recordset(s.report -> 'coverage') AS c (
    scope text,
    source text,
    status text,
    pages integer,
    remaining integer
);

CREATE VIEW vimes_compliance AS
-- Preserve the reporting view's existing column order.
-- noqa: disable=ST06
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    r.repository,
    r.branch,
    r.result ->> 'status' AS status,
    r.result ->> 'reason' AS reason,
    r.active_rules,
    r.visible_rulesets,
    r.actions_enabled
FROM insight_observations AS s
CROSS JOIN LATERAL jsonb_to_recordset(s.report -> 'repositories')
    AS r (
        repository text,
        branch text,
        result jsonb,
        active_rules integer,
        visible_rulesets integer,
        actions_enabled boolean
    );
-- noqa: enable=ST06

CREATE VIEW vimes_runners AS
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    r.scope,
    r.id,
    r.name,
    r.os,
    r.status,
    r.busy
FROM insight_observations AS s
CROSS JOIN LATERAL jsonb_to_recordset(s.report -> 'runners') AS r (
    scope text,
    id bigint,
    name text,
    os text,
    status text,
    busy boolean
);

CREATE VIEW vimes_runner_groups AS
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    g.id,
    g.name,
    g.visibility,
    g.runners,
    g.repositories
FROM insight_observations AS s
CROSS JOIN LATERAL jsonb_to_recordset(s.report -> 'groups')
    AS g (
        id bigint,
        name text,
        visibility text,
        runners integer,
        repositories integer
    );

CREATE VIEW vimes_actions_jobs AS
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    j.repository,
    j.id,
    j.run_id,
    j.run_attempt,
    j.workflow_name,
    j.name,
    j.status,
    j.conclusion,
    j.created_at,
    j.started_at,
    j.completed_at,
    j.runner_name,
    j.link,
    CASE
        WHEN
            j.started_at >= j.created_at
            THEN
                extract(
                    EPOCH FROM j.started_at - j.created_at
                )::double precision
    END AS wait_seconds,
    CASE
        WHEN
            j.completed_at >= j.started_at
            THEN
                extract(
                    EPOCH FROM j.completed_at - j.started_at
                )::double precision
    END AS duration_seconds
FROM insight_observations AS s
CROSS JOIN LATERAL jsonb_to_recordset(s.report -> 'jobs')
    AS j (
        repository text,
        id bigint,
        run_id bigint,
        run_attempt integer,
        workflow_name text,
        name text,
        status text,
        conclusion text,
        created_at timestamptz,
        started_at timestamptz,
        completed_at timestamptz,
        runner_name text,
        link text
    );

-- +goose Down
DROP VIEW vimes_actions_jobs,
vimes_runner_groups,
vimes_runners,
vimes_compliance,
vimes_endpoint_coverage,
vimes_collection_health;
DROP TABLE insight_observations;
