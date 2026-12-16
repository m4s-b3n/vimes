-- Read-only Grafana role for Vimes reporting views. Run after `vimes migrate`
-- as a role that owns the Vimes schema; set REPORTING_PASSWORD in psql's
-- environment:
--   REPORTING_PASSWORD=... psql -X -v ON_ERROR_STOP=1 \
--     -f deploy/postgres/reporting-role.sql
-- The role reads views only, never base tables or github_response_cache.
\getenv reader_password REPORTING_PASSWORD
SELECT 'CREATE ROLE vimes_grafana LOGIN'
WHERE NOT EXISTS (
    SELECT 1 FROM pg_roles
    WHERE rolname = 'vimes_grafana'
) \gexec
ALTER ROLE vimes_grafana PASSWORD :'reader_password';
SELECT format('REVOKE TEMPORARY ON DATABASE %I FROM PUBLIC', current_database())
\gexec
GRANT USAGE ON SCHEMA public TO vimes_grafana;
GRANT SELECT
ON public.vimes_inventory_history, public.vimes_repository_history,
public.vimes_collection_health, public.vimes_endpoint_coverage,
public.vimes_compliance, public.vimes_runners, public.vimes_runner_groups,
public.vimes_actions_jobs, public.vimes_findings, public.vimes_controls
TO vimes_grafana;
