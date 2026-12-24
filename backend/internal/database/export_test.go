package database

import (
	"maps"
	"slices"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/rotisserie/eris"
)

var ConvertSchemeForMigrateForTest = convertSchemeForMigrate

// Close the migrate instance before invoking Migrate again to avoid locking the database.
func NewMigrateInstanceForTest(dsn string) (*migrate.Migrate, error) {
	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	return migrate.NewWithSourceInstance("iofs", src, convertSchemeForMigrate(dsn))
}

// MigrationVersionsForTest returns every embedded migration version in ascending order.
func MigrationVersionsForTest() ([]uint, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, eris.Wrap(err, "database: read embedded migrations")
	}
	type pair struct{ up, down bool }
	versions := make(map[uint]pair)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		m, err := source.Parse(entry.Name())
		if err != nil {
			return nil, eris.Wrapf(err, "database: parse migration %s", entry.Name())
		}
		files := versions[m.Version]
		if m.Direction == source.Up {
			files.up = true
		} else {
			files.down = true
		}
		versions[m.Version] = files
	}
	for version, files := range versions {
		if !files.up || !files.down {
			return nil, eris.Errorf("database: migration %d requires both up and down SQL files", version)
		}
	}
	return slices.Sorted(maps.Keys(versions)), nil
}
