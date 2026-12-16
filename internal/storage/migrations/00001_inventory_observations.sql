-- +goose Up
CREATE TABLE inventory_observations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization text NOT NULL,
    observed_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    collection_complete boolean NOT NULL,
    page_count integer NOT NULL CHECK (page_count >= 0),
    repository_count integer NOT NULL CHECK (repository_count >= 0)
);

CREATE INDEX inventory_observations_org_time_idx
ON inventory_observations (organization, observed_at DESC);

CREATE TABLE repository_observations (
    observation_id bigint NOT NULL REFERENCES inventory_observations (
        id
    ) ON DELETE CASCADE,
    github_repository_id bigint NOT NULL CHECK (github_repository_id > 0),
    name text NOT NULL, -- noqa: RF04
    full_name text NOT NULL,
    is_private boolean NOT NULL,
    is_archived boolean NOT NULL,
    default_branch text,
    PRIMARY KEY (observation_id, github_repository_id)
);

CREATE INDEX repository_observations_id_idx
ON repository_observations (github_repository_id, observation_id);

CREATE VIEW vimes_inventory_history AS
SELECT
    id,
    organization,
    observed_at,
    recorded_at,
    collection_complete,
    page_count,
    repository_count
FROM inventory_observations;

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

-- +goose Down
DROP VIEW vimes_repository_history;
DROP VIEW vimes_inventory_history;
DROP TABLE repository_observations;
DROP TABLE inventory_observations;
