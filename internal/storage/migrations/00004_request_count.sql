-- +goose Up
CREATE OR REPLACE VIEW vimes_collection_health AS
SELECT id, organization, started_at, finished_at, state,
       extract(epoch FROM finished_at - started_at)::double precision AS duration_seconds,
       (SELECT sum(pages) FROM jsonb_to_recordset(report->'coverage') AS c(pages integer)) AS endpoint_pages,
       (SELECT min(remaining) FROM jsonb_to_recordset(report->'coverage') AS c(remaining integer)) AS min_rate_remaining,
       (report->>'requests')::integer AS requests
FROM insight_observations;

-- +goose Down
DROP VIEW vimes_collection_health;
CREATE VIEW vimes_collection_health AS
SELECT id, organization, started_at, finished_at, state,
       extract(epoch FROM finished_at - started_at)::double precision AS duration_seconds,
       (SELECT sum(pages) FROM jsonb_to_recordset(report->'coverage') AS c(pages integer)) AS endpoint_pages,
       (SELECT min(remaining) FROM jsonb_to_recordset(report->'coverage') AS c(remaining integer)) AS min_rate_remaining
FROM insight_observations;
