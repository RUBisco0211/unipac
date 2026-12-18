package cache

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

//go:embed schema.sql
var schemaSQL string

func (m *Cache) createPackageCacheTable() error {
	if _, err := m.db.ExecContext(m.ctx, schemaSQL); err != nil {
		return err
	}
	if err := m.addDetailColumns(); err != nil {
		return err
	}
	return m.migrateToIDPrimaryKey()
}

// addDetailColumns gives a database written before the package page existed its
// two columns: SQLite has no "ADD COLUMN IF NOT EXISTS", so the table's own shape
// decides.
func (m *Cache) addDetailColumns() error {
	var names []string
	if err := m.db.SelectContext(m.ctx, &names,
		"SELECT name FROM pragma_table_info('installed_package_cache')"); err != nil {
		return err
	}
	have := make(map[string]bool, len(names))
	for _, name := range names {
		have[name] = true
	}
	for _, column := range []struct{ name, kind string }{
		{"detail", "TEXT"},
		{"detail_fetched_at", "INTEGER"},
	} {
		if have[column.name] {
			continue
		}
		if _, err := m.db.ExecContext(m.ctx,
			"ALTER TABLE installed_package_cache ADD COLUMN "+column.name+" "+column.kind); err != nil {
			return err
		}
	}
	return nil
}

// migrateToIDPrimaryKey upgrades older caches whose primary key was
// (name, manager) to (id, manager) so managers with non-unique display names
// (such as mas) can store distinct rows under their manager-scoped IDs.
func (m *Cache) migrateToIDPrimaryKey() (err error) {
	var names []string
	if err := m.db.SelectContext(m.ctx, &names,
		"SELECT name FROM pragma_table_info('installed_package_cache')"); err != nil {
		return err
	}
	for _, name := range names {
		if name == "id" {
			return nil
		}
	}

	tx, err := m.db.Beginx()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if _, err = tx.ExecContext(m.ctx, `DROP TABLE IF EXISTS installed_package_cache_v1`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(m.ctx, `ALTER TABLE installed_package_cache RENAME TO installed_package_cache_v1`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(m.ctx, schemaSQL); err != nil {
		return err
	}
	if _, err = tx.ExecContext(m.ctx, `INSERT OR REPLACE INTO installed_package_cache
		(id, name, fullname, version, latest_version, manager, installed, outdated, description, detail, detail_fetched_at)
		SELECT
			CASE WHEN manager = 'mas' AND fullname IS NOT NULL AND TRIM(fullname) != '' THEN TRIM(fullname) ELSE name END,
			name,
			CASE WHEN manager = 'mas' THEN TRIM(COALESCE(fullname, '')) ELSE COALESCE(fullname, '') END,
			version, COALESCE(latest_version, ''), manager, installed, outdated, COALESCE(description, ''), detail, detail_fetched_at
		FROM installed_package_cache_v1
		ORDER BY COALESCE(detail_fetched_at, 0) ASC`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(m.ctx, `DROP TABLE installed_package_cache_v1`); err != nil {
		return err
	}
	return tx.Commit()
}

func (m *Cache) List() ([]manager.Package, error) {
	result := make([]manager.Package, 0)
	err := m.db.SelectContext(m.ctx, &result, `SELECT id, name,
		COALESCE(fullname, '') AS fullname, version,
		COALESCE(latest_version, '') AS latest_version, manager, installed, outdated,
		COALESCE(description, '') AS description
		FROM installed_package_cache ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return result, nil
}

//func (m *Manager) InsertPackages(pkgs []pkg.Package) error {
//	err := m.DB.NamedExecContext(m.Ctx)
//}

// UpdateCache installs a scan's snapshot. A package that is still installed keeps
// its row and, when its version has not changed, the page read for it; one that is
// gone loses its row. An empty list clears the cache: callers decide whether an
// empty scan is trustworthy, so that a failed scan can keep the previous snapshot
// while a real "nothing is installed" clears it.
func (m *Cache) UpdateCache(pkgs []manager.Package) (err error) {
	tx, err := m.db.Beginx()
	if err != nil {
		slog.ErrorContext(m.ctx, "Failed to begin transaction for updating package cache", "error", err)
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			slog.ErrorContext(m.ctx, "Failed to roll back the package cache update", "error", rollbackErr)
		}
	}()

	normalized := make([]manager.Package, len(pkgs))
	for i, pkg := range pkgs {
		pkg.ID = pkg.CanonicalID()
		normalized[i] = pkg
	}

	// The scan's own keys decide what is gone, which is what lets the rest of a
	// row survive: a table of the scan, then the rows it does not name.
	if _, err = tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS scan_keys (
		id TEXT NOT NULL, manager TEXT NOT NULL, PRIMARY KEY(id, manager))`); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM scan_keys"); err != nil {
		return err
	}
	if len(normalized) > 0 {
		if _, err = tx.NamedExecContext(m.ctx,
			"INSERT OR IGNORE INTO scan_keys (id, manager) VALUES (:id, :manager)", normalized); err != nil {
			return err
		}
	}

	// A package already cached is updated in place, and a version or fullname
	// change takes its page with it: the facts describe that package version.
	query := `INSERT INTO installed_package_cache
			(id, name, fullname, version, latest_version, manager, installed, outdated, description)
			VALUES (:id, :name, :fullname, :version, :latest_version, :manager, :installed, :outdated, :description)
			ON CONFLICT(id, manager) DO UPDATE SET
				name = excluded.name,
				latest_version = excluded.latest_version,
				installed = excluded.installed,
				outdated = excluded.outdated,
				description = excluded.description,
				detail = CASE
					WHEN installed_package_cache.version = excluded.version
					 AND COALESCE(installed_package_cache.fullname, '') = COALESCE(excluded.fullname, '')
					THEN installed_package_cache.detail ELSE NULL END,
				detail_fetched_at = CASE
					WHEN installed_package_cache.version = excluded.version
					 AND COALESCE(installed_package_cache.fullname, '') = COALESCE(excluded.fullname, '')
					THEN installed_package_cache.detail_fetched_at ELSE NULL END,
				fullname = excluded.fullname,
				version = excluded.version`
	if len(normalized) > 0 {
		if _, err = tx.NamedExecContext(m.ctx, query, normalized); err != nil {
			slog.ErrorContext(m.ctx, "Failed to write the package cache", "error", err)
			return err
		}
	}
	if _, err = tx.Exec(`DELETE FROM installed_package_cache WHERE NOT EXISTS (
		SELECT 1 FROM scan_keys WHERE scan_keys.id = installed_package_cache.id
			AND scan_keys.manager = installed_package_cache.manager)`); err != nil {
		return err
	}
	return tx.Commit()
}

// PackageDetail is the page kept for a package, and whether it is fresh enough to
// show without reading it again.
func (m *Cache) PackageDetail(managerID, pkgID, fullname, version string) (manager.Detail, bool, error) {
	var row struct {
		Detail    *string `db:"detail"`
		FetchedAt *int64  `db:"detail_fetched_at"`
	}
	err := m.db.GetContext(m.ctx, &row, `SELECT detail, detail_fetched_at FROM installed_package_cache
		WHERE id = ? AND manager = ? AND version = ? AND COALESCE(fullname, '') = ?`,
		pkgID, managerID, version, fullname)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return manager.Detail{}, false, nil
		}
		return manager.Detail{}, false, err
	}
	if row.Detail == nil || row.FetchedAt == nil {
		return manager.Detail{}, false, nil
	}
	if time.Since(time.Unix(*row.FetchedAt, 0)) > detailTTL {
		return manager.Detail{}, false, nil
	}
	var detail manager.Detail
	if err := json.Unmarshal([]byte(*row.Detail), &detail); err != nil {
		return manager.Detail{}, false, nil
	}
	return detail, true, nil
}

// SavePackageDetail keeps a package's page, which survives the scans that follow
// while the version is the same. The page's summary also becomes the row's
// description when the listing that wrote the row had none: npm, bun, cargo and
// pip print names and versions, so their rows are described from the page.
func (m *Cache) SavePackageDetail(managerID, pkgID, fullname, version string, detail manager.Detail) error {
	data, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = m.db.ExecContext(m.ctx, `UPDATE installed_package_cache SET
			detail = ?, detail_fetched_at = ?,
			description = CASE WHEN description IS NULL OR description = '' THEN ? ELSE description END
		WHERE id = ? AND manager = ? AND version = ? AND COALESCE(fullname, '') = ?`,
		string(data), time.Now().Unix(), detail.Summary, pkgID, managerID, version, fullname)
	return err
}

// detailTTL is how long a package's page is shown without reading it again: a
// project's page changes rarely, and a version that does is a different entry.
const detailTTL = 10 * time.Minute
