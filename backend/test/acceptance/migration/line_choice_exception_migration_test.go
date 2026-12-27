package migration

import (
	"context"
	"io/fs"
	"testing"

	"laguna-escondida/backend/internal/platform/postgres/migrations"
	"laguna-escondida/backend/test/acceptance/testsupport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMigration_LineChoiceIsException_UpAndDown(t *testing.T) {
	if !gateEnabled() {
		t.Skip("Skipping acceptance test. Set RUN_ACCEPTANCE_TESTS=true to run (needs Docker or DB_HOST).")
	}

	ctx := context.Background()
	base, container := resolveConn(t, ctx)
	if container != nil {
		defer func() { _ = container.Terminate(ctx) }()
	}

	for _, tc := range []struct {
		name    string
		set     fs.FS
		version uint
	}{
		{"cloud", migrations.Cloud, 107},
		{"edge", migrations.Edge, 91},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbName := "laguna_accept_line_choice_exception_" + tc.name
			recreateDatabase(t, base, dbName)
			m, err := testsupport.NewMigrator(tc.set, base.migrateURL(dbName))
			require.NoError(t, err)
			defer func() { _, _ = m.Close() }()
			require.NoError(t, m.Migrate(tc.version))

			db := openGorm(t, base.gormDSN(dbName))
			defer closeGorm(db)

			assertExceptionColumn(t, db)

			require.NoError(t, m.Steps(-1), "down")
			_, found := exceptionColumn(t, db)
			assert.False(t, found, "down drops the column")

			require.NoError(t, m.Up(), "and up again")
			assertExceptionColumn(t, db)
		})
	}
}

type columnInfo struct {
	IsNullable    string
	ColumnDefault string
}

func exceptionColumn(t *testing.T, db *gorm.DB) (columnInfo, bool) {
	t.Helper()
	var rows []columnInfo
	require.NoError(t, db.Raw(`SELECT is_nullable, coalesce(column_default, '') AS column_default FROM information_schema.columns
		WHERE table_name = 'open_bill_product_choices' AND column_name = 'is_exception'`).Scan(&rows).Error)
	if len(rows) == 0 {
		return columnInfo{}, false
	}
	return rows[0], true
}

func assertExceptionColumn(t *testing.T, db *gorm.DB) {
	t.Helper()
	col, found := exceptionColumn(t, db)
	require.True(t, found, "is_exception exists")
	assert.Equal(t, "NO", col.IsNullable)
	assert.Equal(t, "false", col.ColumnDefault)
}
