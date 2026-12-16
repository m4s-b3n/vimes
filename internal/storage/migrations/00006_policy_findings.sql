-- +goose Up
-- One row per repository and control. Reports collected before the policy
-- baseline only stored the default-branch result, which is mapped onto its
-- control so history stays continuous.
CREATE VIEW vimes_findings AS
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    r.repository,
    f.control,
    c.title AS control_title,
    c.severity,
    f.status,
    f.reason,
    f.exception ->> 'reason' AS exception_reason,
    (f.exception ->> 'expires')::date AS exception_expires,
    (f.exception ->> 'active')::boolean AS exception_active,
    f.exception ->> 'reference' AS exception_reference,
    COALESCE(r.carried_forward, false) AS carried_forward,
    COALESCE(r.observed_at, s.finished_at) AS evidence_observed_at
FROM insight_observations AS s
CROSS JOIN
    LATERAL JSONB_TO_RECORDSET(s.report -> 'repositories')
        AS r (
            repository text,
            result jsonb,
            findings jsonb,
            observed_at timestamptz,
            carried_forward boolean
        )
CROSS JOIN
    LATERAL JSONB_TO_RECORDSET(
        COALESCE(r.findings, JSONB_BUILD_ARRAY(JSONB_BUILD_OBJECT(
            'control',
            'default-branch-protected',
            'status',
            r.result ->> 'status',
            'reason',
            r.result ->> 'reason'
        )))
    )
        AS f (control text, status text, reason text, exception jsonb)
LEFT JOIN LATERAL (
    SELECT
        c.title,
        c.severity
    FROM
        JSONB_TO_RECORDSET(s.report -> 'controls')
            AS c (id text, title text, severity text)
    WHERE c.id = f.control
    ORDER BY c.title, c.severity
    LIMIT 1
) AS c ON true;

CREATE VIEW vimes_controls AS
-- Keep the existing public view column order.
-- noqa: disable=ST06
SELECT
    s.id AS observation_id,
    s.organization,
    s.finished_at AS observed_at,
    s.report ->> 'baseline' AS baseline,
    c.id AS control,
    c.title,
    c.severity,
    c.source,
    c.description,
    c.reference
FROM insight_observations AS s
CROSS JOIN LATERAL JSONB_TO_RECORDSET(s.report -> 'controls')
    AS c (
        id text,
        title text,
        severity text,
        source text,
        description text,
        reference text
    );
-- noqa: enable=ST06

-- +goose Down
DROP VIEW vimes_controls, vimes_findings;
