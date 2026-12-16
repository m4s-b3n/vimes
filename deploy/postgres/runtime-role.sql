-- Run as the schema owner after vimes migrate, in a dedicated Vimes database.
-- The DBA must provision vimes_collector as a login without elevated roles.
BEGIN;
GRANT USAGE ON SCHEMA public TO vimes_collector;
GRANT SELECT, INSERT, DELETE ON public.inventory_observations
TO vimes_collector;
GRANT INSERT ON public.repository_observations TO vimes_collector;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.insight_observations
TO vimes_collector;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.github_response_cache
TO vimes_collector;
COMMIT;
