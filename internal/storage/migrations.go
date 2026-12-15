package storage

import "embed"

//go:embed migrations/*.sql
var migrationFiles embed.FS
