-- +goose Up
CREATE OR REPLACE VIEW vimes_collection_health AS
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
        AS min_rate_remaining,
    (i.report ->> 'requests')::integer AS requests
FROM insight_observations AS i;

-- +goose Down
DROP VIEW vimes_collection_health;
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
