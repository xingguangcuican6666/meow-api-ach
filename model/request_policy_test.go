package model

import (
	"errors"
	"maps"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestRequestPolicyDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "policy_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			previousDB, previousType, previousSnapshot := DB, common.MainDatabaseType(), CurrentRequestPolicy()
			common.OptionMapRWMutex.Lock()
			previousOptions := maps.Clone(common.OptionMap)
			common.OptionMap = maps.Clone(previousSnapshot.Options)
			common.OptionMapRWMutex.Unlock()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				require.NoError(t, db.Migrator().DropTable(&Option{}))
				for k, v := range previousSnapshot.Options {
					require.NoError(t, updateOptionMap(k, v))
				}
				requestPolicySnapshot.Store(previousSnapshot)
				common.OptionMapRWMutex.Lock()
				common.OptionMap = previousOptions
				common.OptionMapRWMutex.Unlock()
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				require.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&Option{}))
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)
			rules := `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}],"ttl_seconds":0,"skip_retry_on_failure":false,"include_using_group":false,"param_override_template":{"temperature":0},"future_field":{"enabled":false}}]`
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "2", "channel_affinity_setting.rules": rules}))
			assert.Equal(t, 2, CurrentRequestPolicy().RetryTimes)
			assert.Equal(t, 2, CurrentRequestPolicy().Routing.RetryTimes)
			assert.Equal(t, 2, operation_setting.GetRoutingSetting().RetryTimes, "the registered routing setting follows the same write")
			require.NoError(t, UpdateOption("AutomaticRetryStatusCodes", "429,500-503"))
			assert.Equal(t, "429,500-503", CurrentRequestPolicy().Options["AutomaticRetryStatusCodes"])
			assert.Equal(t, "429,500-503", operation_setting.AutomaticRetryStatusCodesToString())
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"request_policy_setting.mode": "off"}), "the removed mode switch is not a policy option")
			assert.False(t, CurrentRequestPolicy().Affinity.Rules[0].SkipRetryOnFailure)
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"])
			loadOptionsFromDatabase()
			loadOptionsFromDatabase()
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"], "legacy rule JSON survives reloads without dropping extension fields")
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.session_mode": "strict"}))
			loadOptionsFromDatabase()
			loadOptionsFromDatabase()
			assert.Equal(t, "strict", CurrentRequestPolicy().Affinity.SessionMode)
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"], "a global mode never rewrites rule fields")
			snapshot := CurrentRequestPolicy()
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.session_mode": "unknown"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			for _, value := range []string{"-1", "1.5", "bad", strconv.Itoa(math.MaxInt)} {
				assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": value}))
				assert.Same(t, snapshot, CurrentRequestPolicy())
			}
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.rules": "[", "RetryTimes": "8"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			var option Option
			require.NoError(t, db.Where(map[string]any{"key": "RetryTimes"}).First(&option).Error)
			assert.Equal(t, "2", option.Value)
			require.NoError(t, db.Callback().Update().Before("gorm:update").Register("policy_fail", func(tx *gorm.DB) {
				if tx.Statement.Table == "policy_test_options" {
					tx.AddError(errors.New("save rejected"))
				}
			}))
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "8", "channel_affinity_setting.session_mode": "off"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			require.NoError(t, db.Callback().Update().Remove("policy_fail"))
			option = Option{}
			require.NoError(t, db.Where(map[string]any{"key": "RetryTimes"}).First(&option).Error)
			assert.Equal(t, "2", option.Value)
			loadOptionsFromDatabase()
			assert.Equal(t, "strict", CurrentRequestPolicy().Affinity.SessionMode, "a failed save keeps the persisted global mode")
			operatorMap := `{"gpt-4o":12}`
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"model_operator_setting.enabled": "true", "model_operator_setting.model_channel_map": operatorMap}))
			operatorSnapshot := CurrentRequestPolicy()
			assert.True(t, operatorSnapshot.ModelOperator.Enabled)
			assert.Equal(t, map[string]int{"gpt-4o": 12}, operatorSnapshot.ModelOperator.ModelChannelMap)
			loadOptionsFromDatabase()
			assert.Equal(t, operatorMap, CurrentRequestPolicy().Options["model_operator_setting.model_channel_map"], "the operator map survives a reload without losing models")
			assert.True(t, CurrentRequestPolicy().ModelOperator.Enabled, "the enabled switch survives a reload too")
			for _, value := range []string{"[", `{"gpt-4o":0}`, `{"":"3"}`} {
				assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"model_operator_setting.model_channel_map": value}), value)
				assert.Equal(t, operatorMap, CurrentRequestPolicy().Options["model_operator_setting.model_channel_map"], "a rejected operator map keeps the stored one")
			}
			operatorSnapshot = CurrentRequestPolicy()
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"model_operator_setting.unknown": "1"}), "only the documented operator fields are accepted")
			assert.Same(t, operatorSnapshot, CurrentRequestPolicy())
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"model_operator_setting.enabled": "false"}))
			assert.False(t, CurrentRequestPolicy().ModelOperator.Enabled)
			assert.Equal(t, map[string]int{"gpt-4o": 12}, CurrentRequestPolicy().ModelOperator.ModelChannelMap, "switching the mechanism off keeps the map for a later re-enable")
			multimodalMap := `{"gpt-4o":[12,13]}`
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"multimodal_routing_setting.enabled": "true", "multimodal_routing_setting.model_channel_map": multimodalMap}))
			assert.True(t, CurrentRequestPolicy().Multimodal.Enabled)
			assert.Equal(t, map[string][]int{"gpt-4o": {12, 13}}, CurrentRequestPolicy().Multimodal.ModelChannelMap)
			loadOptionsFromDatabase()
			assert.Equal(t, multimodalMap, CurrentRequestPolicy().Options["multimodal_routing_setting.model_channel_map"], "the multimodal map survives a reload")
			assert.True(t, CurrentRequestPolicy().Multimodal.Enabled, "the multimodal switch survives a reload too")
			for _, value := range []string{"[", `{"gpt-4o":[0]}`, `{"gpt-4o":[]}`, `{"gpt-4o":[12,12]}`, `{"":[12]}`} {
				assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"multimodal_routing_setting.model_channel_map": value}), value)
				assert.Equal(t, multimodalMap, CurrentRequestPolicy().Options["multimodal_routing_setting.model_channel_map"], "a rejected multimodal map keeps the stored one")
			}
			multimodalSnapshot := CurrentRequestPolicy()
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"multimodal_routing_setting.unknown": "1"}), "only the documented multimodal fields are accepted")
			assert.Same(t, multimodalSnapshot, CurrentRequestPolicy())
		})
	}
}

func TestInitOptionMapPublishesStoredRetryTimes(t *testing.T) {
	db := useFrontendOptionMigrationDB(t)
	previousSnapshot := CurrentRequestPolicy()
	previousOptions := maps.Clone(common.OptionMap)
	t.Cleanup(func() {
		requestPolicySnapshot.Store(previousSnapshot)
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptions
		common.OptionMapRWMutex.Unlock()
		initCol()
	})
	require.NoError(t, db.Create(&Option{Key: "routing_setting.retry_times", Value: "7"}).Error)

	InitOptionMap()
	assert.Equal(t, "7", common.OptionMap["routing_setting.retry_times"])
	assert.Equal(t, "7", common.OptionMap["RetryTimes"], "the flat legacy key mirrors the stored routing value")
	assert.Equal(t, 7, CurrentRequestPolicy().RetryTimes)
}

func TestUpdateRequestPolicyPublishesRetryTimesIntoLegacyFlatKey(t *testing.T) {
	db := useFrontendOptionMigrationDB(t)
	previousSnapshot := CurrentRequestPolicy()
	previousOptions := maps.Clone(common.OptionMap)
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		requestPolicySnapshot.Store(previousSnapshot)
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptions
		common.OptionMapRWMutex.Unlock()
		initCol()
	})

	require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"routing_setting.retry_times": "8"}))
	assert.Equal(t, "8", CurrentRequestPolicy().Options["routing_setting.retry_times"])
	assert.Equal(t, 8, CurrentRequestPolicy().RetryTimes)
	common.OptionMapRWMutex.RLock()
	flat := common.OptionMap["RetryTimes"]
	common.OptionMapRWMutex.RUnlock()
	assert.Equal(t, "8", flat, "old admin pages still read the flat key, so it must mirror the routing value")

	var stored Option
	require.NoError(t, db.Where(&Option{Key: "RetryTimes"}).First(&stored).Error)
	assert.Equal(t, "8", stored.Value)
	stored = Option{}
	require.NoError(t, db.Where(&Option{Key: "routing_setting.retry_times"}).First(&stored).Error)
	assert.Equal(t, "8", stored.Value, "both names are persisted so a reload cannot revive a stale routing value")

	require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "5"}))
	stored = Option{}
	require.NoError(t, db.Where(&Option{Key: "routing_setting.retry_times"}).First(&stored).Error)
	assert.Equal(t, "5", stored.Value, "a write through the flat key updates the routing row too")
}
