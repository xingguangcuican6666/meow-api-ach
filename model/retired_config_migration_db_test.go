package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestMigrateRetiredConfigOptionsRunsOnEveryDatabase runs the retired-config
// migration on each supported database so the prefix LIKE deletion and the
// legacy group-ratio move are exercised on real dialects. MySQL/PostgreSQL
// cases are skipped unless TEST_MYSQL_DSN / TEST_POSTGRES_DSN are configured.
func TestMigrateRetiredConfigOptionsRunsOnEveryDatabase(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "retired.db"))
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

			// The migration targets the fixed options table, so this runs in its
			// own schema/database instead of a table name override.
			t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(&Option{})) })
			require.NoError(t, db.AutoMigrate(&Option{}))

			previousDB := DB
			previousType := common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(dialectType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
			})

			rows := []Option{
				{Key: "TaskEnabled", Value: "true"},
				{Key: "FileUploadPermission", Value: "1"},
				{Key: "zliu_router.trigger_model", Value: "zliu-auto"},
				{Key: "task_pricing_setting.sora_size_ratio", Value: `{}`},
				{Key: "group_ratio_setting.group_ratio", Value: `{"default":1.5}`},
			}
			require.NoError(t, DB.Create(&rows).Error)

			require.NoError(t, MigrateRetiredConfigOptions())

			var remaining int64
			require.NoError(t, DB.Model(&Option{}).Where(commonKeyCol+" IN ?", []string{
				"TaskEnabled", "FileUploadPermission", "zliu_router.trigger_model",
				"task_pricing_setting.sora_size_ratio", "group_ratio_setting.group_ratio",
			}).Count(&remaining).Error)
			assert.Zero(t, remaining)

			var flat Option
			require.NoError(t, DB.Where(commonKeyCol+" = ?", "GroupRatio").First(&flat).Error)
			assert.JSONEq(t, `{"default":1.5}`, flat.Value)

			// A second run must not change anything.
			before, err := AllOption()
			require.NoError(t, err)
			require.NoError(t, MigrateRetiredConfigOptions())
			after, err := AllOption()
			require.NoError(t, err)
			assert.ElementsMatch(t, before, after)
		})
	}
}

func dialectType(dialect string) common.DatabaseType {
	switch dialect {
	case "mysql":
		return common.DatabaseTypeMySQL
	case "postgres":
		return common.DatabaseTypePostgreSQL
	default:
		return common.DatabaseTypeSQLite
	}
}
