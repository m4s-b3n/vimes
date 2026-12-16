-- +goose Up
CREATE OR REPLACE VIEW vimes_repository_history AS
SELECT
    inventory.organization,
    inventory.observed_at,
    inventory.collection_complete,
    repository.github_repository_id,
    repository.name,
    repository.full_name,
    repository.is_private,
    repository.is_archived,
    repository.default_branch,
    inventory.id AS observation_id,
    inventory.recorded_at
FROM inventory_observations AS inventory
INNER JOIN repository_observations AS repository
    ON inventory.id = repository.observation_id;

-- +goose Down
DROP VIEW vimes_repository_history;
CREATE VIEW vimes_repository_history AS
SELECT
    inventory.organization,
    inventory.observed_at,
    inventory.collection_complete,
    repository.github_repository_id,
    repository.name,
    repository.full_name,
    repository.is_private,
    repository.is_archived,
    repository.default_branch
FROM inventory_observations AS inventory
INNER JOIN repository_observations AS repository
    ON inventory.id = repository.observation_id;
