/*
Copyright (C) 2023-2026 xingguangcuican6666

This file is part of new-api, which is licensed under the GNU Affero General
Public License v3.0. Original project: https://github.com/QuantumNous/new-api

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/

package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupPersonalChannelTest provides a SQLite database with the channel tables
// migrated and a BYOK setting restored after the test.
func setupPersonalChannelTest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	previous := *operation_setting.GetBYOKSetting()
	t.Cleanup(func() { *operation_setting.GetBYOKSetting() = previous })
	*operation_setting.GetBYOKSetting() = operation_setting.BYOKSetting{
		Enabled:             true,
		AllowedChannelTypes: []int{1},
		EditableFields: []string{
			operation_setting.BYOKFieldName,
			operation_setting.BYOKFieldKey,
			operation_setting.BYOKFieldBaseURL,
			operation_setting.BYOKFieldModels,
		},
		AllowCustomBaseURL:  true,
		MaxChannelsPerUser:  2,
		MaxModelsPerChannel: 3,
		GroupRatio:          0.5,
	}
	return db
}

// personalChannelCall runs one personal channel handler with the user id, path
// parameter and JSON body the production route would have supplied.
type personalChannelCall struct {
	method string
	path   string
	body   string
	userId int
	params map[string]string
}

func runPersonalChannelHandler(t *testing.T, call personalChannelCall, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(call.method, call.path, strings.NewReader(call.body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("id", call.userId)
	c.Set("role", common.RoleCommonUser)
	for key, value := range call.params {
		c.Params = append(c.Params, gin.Param{Key: key, Value: value})
	}
	handler(c)
	return recorder
}

func decodePersonalChannelResponse(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	payload := map[string]any{}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	return payload
}

func TestCreatePersonalChannelPinsOwnerGroupAndDropsLockedFields(t *testing.T) {
	setupPersonalChannelTest(t)
	setting := operation_setting.GetBYOKSetting()
	// Only the name and the credential stay editable; the model list must come
	// from the operator configuration no matter what the body carries.
	setting.EditableFields = []string{operation_setting.BYOKFieldName, operation_setting.BYOKFieldKey}
	setting.ModelPresets = []string{"gpt-4o-mini"}

	recorder := runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPost,
		path:   "/api/user/personal_channels",
		body: `{
			"name": "my-upstream",
			"type": 1,
			"key": "sk-user-secret",
			"base_url": "https://api.example.com",
			"models": "gpt-4o",
			"group": "vip",
			"owner_user_id": 99,
			"status": 0,
			"tag": "admin-tag",
			"weight": 7
		}`,
		userId: 7,
	}, CreatePersonalChannel)

	payload := decodePersonalChannelResponse(t, recorder)
	require.Equal(t, true, payload["success"], recorder.Body.String())
	_, leaksKey := payload["key"]
	assert.False(t, leaksKey, "the response must never carry the owner's credential")

	var stored model.Channel
	require.NoError(t, model.DB.Where("owner_user_id = ?", 7).First(&stored).Error)
	assert.Equal(t, "byok_7", stored.Group)
	assert.Equal(t, 7, stored.OwnerUserId)
	assert.Equal(t, common.ChannelStatusEnabled, stored.Status)
	assert.Nil(t, stored.Tag)
	assert.Equal(t, "my-upstream", stored.Name)
	assert.Equal(t, "sk-user-secret", stored.Key)
	var abilityCount int64
	require.NoError(t, model.DB.Model(&model.Ability{}).Where("channel_id = ?", stored.Id).Count(&abilityCount).Error)
	assert.EqualValues(t, 1, abilityCount, "abilities must be created for the personal group")
}

func TestPersonalChannelRejectsForeignOwnerAndOverLimit(t *testing.T) {
	setupPersonalChannelTest(t)
	owned := &model.Channel{Name: "owner-seven", Type: 1, Key: "sk-seven", Models: "gpt-4o", Group: "byok_7", OwnerUserId: 7, Status: common.ChannelStatusEnabled}
	require.NoError(t, owned.Insert())

	// Another user may neither read, update nor delete the channel.
	ownedID := strconv.Itoa(owned.Id)
	for _, tc := range []struct {
		name    string
		call    personalChannelCall
		handler gin.HandlerFunc
	}{
		{name: "discover", call: personalChannelCall{method: http.MethodPost, path: "/api/user/personal_channels/models", body: `{"id":` + ownedID + `}`, userId: 8}, handler: FetchPersonalChannelModels},
		{name: "read", call: personalChannelCall{method: http.MethodGet, path: "/api/user/personal_channels/" + ownedID, params: map[string]string{"id": ownedID}, userId: 8}, handler: GetPersonalChannel},
		{name: "update", call: personalChannelCall{method: http.MethodPut, path: "/api/user/personal_channels/" + ownedID, body: `{"name":"hijack"}`, params: map[string]string{"id": ownedID}, userId: 8}, handler: UpdatePersonalChannel},
		{name: "delete", call: personalChannelCall{method: http.MethodDelete, path: "/api/user/personal_channels/" + ownedID, params: map[string]string{"id": ownedID}, userId: 8}, handler: DeletePersonalChannel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := runPersonalChannelHandler(t, tc.call, tc.handler)
			assert.Equal(t, false, decodePersonalChannelResponse(t, recorder)["success"])
		})
	}
	var stored model.Channel
	require.NoError(t, model.DB.First(&stored, owned.Id).Error)
	assert.Equal(t, "owner-seven", stored.Name)
	assert.Equal(t, "sk-seven", stored.Key)

	// The owner is capped at the configured two channels.
	second := &model.Channel{Name: "owner-seven-2", Type: 1, Key: "sk-seven-2", Models: "gpt-4o", Group: "byok_7", OwnerUserId: 7, Status: common.ChannelStatusEnabled}
	require.NoError(t, second.Insert())
	recorder := runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPost,
		path:   "/api/user/personal_channels",
		body:   `{"name":"third","type":1,"key":"sk-three"}`,
		userId: 7,
	}, CreatePersonalChannel)
	assert.Equal(t, false, decodePersonalChannelResponse(t, recorder)["success"])
	var ownedCount int64
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("owner_user_id = ?", 7).Count(&ownedCount).Error)
	assert.EqualValues(t, 2, ownedCount)
}

func TestPersonalChannelRejectsUnlistedTypeAndUnsafeBaseURL(t *testing.T) {
	setupPersonalChannelTest(t)
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "unlisted channel type", body: `{"name":"claude","type":14,"key":"sk-ant-x"}`},
		{name: "private network base url", body: `{"name":"internal","type":1,"key":"sk-x","base_url":"http://127.0.0.1:8081"}`},
		{name: "credential in base url", body: `{"name":"creds","type":1,"key":"sk-x","base_url":"https://user:pass@api.example.com"}`},
		{name: "models over the limit", body: `{"name":"many","type":1,"key":"sk-x","models":"a,b,c,d"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := runPersonalChannelHandler(t, personalChannelCall{
				method: http.MethodPost,
				path:   "/api/user/personal_channels",
				body:   tc.body,
				userId: 7,
			}, CreatePersonalChannel)
			assert.Equal(t, false, decodePersonalChannelResponse(t, recorder)["success"])
		})
	}
	var count int64
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("owner_user_id = ?", 7).Count(&count).Error)
	assert.EqualValues(t, 0, count, "rejected requests must not persist a channel")
}

func TestPersonalChannelUpdateKeepsTypeAndLockedFields(t *testing.T) {
	setupPersonalChannelTest(t)
	setting := operation_setting.GetBYOKSetting()
	baseURL := "https://api.example.com"
	priority := int64(3)
	channel := &model.Channel{
		Name: "owned", Type: 1, Key: "sk-owned", Models: "gpt-4o", Group: "byok_7", OwnerUserId: 7,
		Status: common.ChannelStatusEnabled, BaseURL: &baseURL, Priority: &priority,
	}
	require.NoError(t, channel.Insert())

	// Only the name is editable here, so the address and priority in the request
	// are ignored instead of being applied, and the stored type is fixed.
	setting.EditableFields = []string{operation_setting.BYOKFieldName}
	recorder := runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPut,
		path:   fmt.Sprintf("/api/user/personal_channels/%d", channel.Id),
		body:   `{"name":"renamed","type":1,"base_url":"https://evil.example.com","priority":900}`,
		userId: 7,
		params: map[string]string{"id": strconv.Itoa(channel.Id)},
	}, UpdatePersonalChannel)
	payload := decodePersonalChannelResponse(t, recorder)
	require.Equal(t, true, payload["success"], payload["message"])

	var stored model.Channel
	require.NoError(t, model.DB.First(&stored, channel.Id).Error)
	assert.Equal(t, "renamed", stored.Name)
	assert.Equal(t, 1, stored.Type)
	assert.Equal(t, baseURL, *stored.BaseURL)
	assert.EqualValues(t, 3, stored.GetPriority())
	assert.Equal(t, "sk-owned", stored.Key, "an update without a key keeps the stored credential")
}

func TestPersonalChannelCreateUsesOperatorPrefillsForEditableFields(t *testing.T) {
	setupPersonalChannelTest(t)
	// The prefills below carry a hostname that does not resolve; the test
	// protects the prefill wiring, not SSRF handling, so DNS is not exercised.
	fetchSetting := system_setting.GetFetchSetting()
	previousSSRF := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = false
	t.Cleanup(func() { fetchSetting.EnableSSRFProtection = previousSSRF })
	setting := operation_setting.GetBYOKSetting()
	setting.EditableFields = []string{
		operation_setting.BYOKFieldName,
		operation_setting.BYOKFieldKey,
		operation_setting.BYOKFieldModels,
		operation_setting.BYOKFieldBaseURL,
		operation_setting.BYOKFieldModelMapping,
		operation_setting.BYOKFieldSystemPrompt,
		operation_setting.BYOKFieldForceFormat,
	}
	setting.DefaultBaseURL = "https://prefill.example.com"
	setting.DefaultModelMapping = `{"gpt-4o":"gpt-4o-2024"}`
	setting.DefaultSystemPrompt = "be brief"
	setting.DefaultForceFormat = true
	setting.TestModelPresets = []string{"gpt-4o-mini"}

	// The request omits the base URL, mapping and system prompt, which must come
	// from the operator prefills. The test-model preset list is only a hint and
	// must not leak into the stored channel.
	recorder := runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPost,
		path:   "/api/user/personal_channels",
		body:   `{"name":"prefilled","type":1,"key":"sk-prefill","models":"gpt-4o"}`,
		userId: 7,
	}, CreatePersonalChannel)
	payload := decodePersonalChannelResponse(t, recorder)
	require.Equal(t, true, payload["success"], payload["message"])

	var stored model.Channel
	require.NoError(t, model.DB.Where("owner_user_id = ?", 7).First(&stored).Error)
	require.NotNil(t, stored.BaseURL)
	assert.Equal(t, "https://prefill.example.com", *stored.BaseURL)
	require.NotNil(t, stored.ModelMapping)
	assert.JSONEq(t, `{"gpt-4o":"gpt-4o-2024"}`, *stored.ModelMapping)
	require.NotNil(t, stored.Setting)
	settingValues := stored.GetSetting()
	assert.Equal(t, "be brief", settingValues.SystemPrompt)
	assert.True(t, settingValues.ForceFormat)

	// A locked field keeps nothing: presets for fields the operator did not
	// expose are ignored rather than written to the user's channel. The user is
	// capped at two channels, so the first one is removed here.
	require.NoError(t, model.DeletePersonalChannel(stored.Id, 7))
	setting.EditableFields = []string{operation_setting.BYOKFieldName, operation_setting.BYOKFieldKey, operation_setting.BYOKFieldModels}
	setting.DefaultBaseURL = "https://locked.example.com"
	recorder = runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPost,
		path:   "/api/user/personal_channels",
		body:   `{"name":"locked","type":1,"key":"sk-locked","models":"gpt-4o"}`,
		userId: 8,
	}, CreatePersonalChannel)
	require.Equal(t, true, decodePersonalChannelResponse(t, recorder)["success"])
	var locked model.Channel
	require.NoError(t, model.DB.Where("owner_user_id = ?", 8).First(&locked).Error)
	// The base_url column has a non-null default, so an unset address reads back
	// as an empty string pointer rather than nil.
	assert.True(t, locked.BaseURL == nil || *locked.BaseURL == "", "a locked base URL stays at the provider default")
}

func TestPersonalChannelCreateWithNoDefaultsConfigured(t *testing.T) {
	setupPersonalChannelTest(t)
	// The operator left every JSON prefill unset. The create path must leave the
	// mapping NULL rather than crash on the missing default.
	setting := operation_setting.GetBYOKSetting()
	setting.EditableFields = []string{
		operation_setting.BYOKFieldName,
		operation_setting.BYOKFieldKey,
		operation_setting.BYOKFieldModels,
		operation_setting.BYOKFieldModelMapping,
		operation_setting.BYOKFieldParamOverride,
		operation_setting.BYOKFieldHeaderOverride,
	}

	recorder := runPersonalChannelHandler(t, personalChannelCall{
		method: http.MethodPost,
		path:   "/api/user/personal_channels",
		body:   `{"name":"no-defaults","type":1,"key":"sk-plain","models":"gpt-4o"}`,
		userId: 9,
	}, CreatePersonalChannel)
	payload := decodePersonalChannelResponse(t, recorder)
	require.Equal(t, true, payload["success"], payload["message"])

	var stored model.Channel
	require.NoError(t, model.DB.Where("owner_user_id = ?", 9).First(&stored).Error)
	assert.Nil(t, stored.ModelMapping)
	assert.Nil(t, stored.ParamOverride)
	assert.Nil(t, stored.HeaderOverride)
}

func TestPersonalChannelRulesOnCreateAndUpdate(t *testing.T) {
	db := setupPersonalChannelTest(t)
	fetch := system_setting.GetFetchSetting()
	old := fetch.EnableSSRFProtection
	fetch.EnableSSRFProtection = false
	t.Cleanup(func() { fetch.EnableSSRFProtection = old })
	setting := operation_setting.GetBYOKSetting()
	setting.FieldRules = map[string]operation_setting.BYOKFieldRule{
		"status":                              {Mode: "fixed", Values: []string{"false"}},
		"upstream_model_update_check_enabled": {Mode: "fixed", Values: []string{"true"}},
		"base_url":                            {Mode: "fixed", Values: []string{"https://api.example.com"}},
		"name":                                {Mode: "fixed", Values: []string{"Managed"}},
		"models":                              {Mode: "choices", Values: []string{"a", "b"}},
		"priority":                            {Mode: "fixed", Values: []string{"0"}},
		"force_format":                        {Mode: "fixed", Values: []string{"true"}},
		"auto_ban":                            {Mode: "fixed", Values: []string{"false"}},
		"openai_organization":                 {Mode: "free"},
		"http_protocol":                       {Mode: "choices", Values: []string{"auto", "http1"}},
		"disable_store":                       {Mode: "fixed", Values: []string{"true"}},
	}
	require.NoError(t, validatePersonalChannelRules(setting.FieldRules))
	call := personalChannelCall{method: http.MethodPost, path: "/api/user/personal_channels", userId: 7}
	for _, body := range []string{
		`{"type":1,"key":"test","models":"a,other","options":{"http_protocol":"auto"}}`,
		`{"type":1,"key":"test","models":"a","options":{"http_protocol":"bad"}}`,
		`{"type":1,"key":"test","options":{"http_protocol":"auto"}}`,
	} {
		call.body = body
		assert.Equal(t, false, decodePersonalChannelResponse(t, runPersonalChannelHandler(t, call, CreatePersonalChannel))["success"])
	}
	call.body = `{"type":1,"key":"test","models":"a,b","name":"ignored","priority":42,"group":"byok_8","options":{"http_protocol":"auto","openai_organization":"org-a","proxy":"ignored"}}`
	result := decodePersonalChannelResponse(t, runPersonalChannelHandler(t, call, CreatePersonalChannel))
	require.Equal(t, true, result["success"], result)
	var stored model.Channel
	require.NoError(t, db.First(&stored).Error)
	assert.Equal(t, "Managed", stored.Name)
	assert.Equal(t, "byok_7", stored.Group)
	assert.False(t, stored.GetAutoBan())
	assert.Zero(t, stored.GetPriority())
	assert.True(t, stored.GetSetting().ForceFormat)
	assert.Empty(t, stored.GetSetting().Proxy)
	assert.True(t, stored.GetOtherSettings().DisableStore)
	call.method = http.MethodPut
	call.params = map[string]string{"id": strconv.Itoa(stored.Id)}
	call.body = `{"models":"other","options":{"http_protocol":"auto"}}`
	assert.Equal(t, false, decodePersonalChannelResponse(t, runPersonalChannelHandler(t, call, UpdatePersonalChannel))["success"])
	setting.FieldRules["name"] = operation_setting.BYOKFieldRule{Mode: "fixed", Values: []string{"Changed"}}
	call.body = `{"models":"b","name":"injected","group":"default","options":{"http_protocol":"http1","openai_organization":"org-b"}}`
	result = decodePersonalChannelResponse(t, runPersonalChannelHandler(t, call, UpdatePersonalChannel))
	require.Equal(t, true, result["success"], result)
	var updated model.Channel
	require.NoError(t, db.First(&updated, stored.Id).Error)
	assert.Equal(t, "Changed", updated.Name)
	assert.Equal(t, "https://api.example.com", updated.GetBaseURL())
	assert.Equal(t, common.ChannelStatusManuallyDisabled, updated.Status)
	assert.False(t, updated.GetOtherSettings().UpstreamModelUpdateCheckEnabled)
	assert.Equal(t, "true", sanitizePersonalChannel(&updated).Options["upstream_model_update_check_enabled"])
	assert.Equal(t, "byok_7", updated.Group)
	assert.Equal(t, "org-b", derefString(updated.OpenAIOrganization))
	assert.Equal(t, "http1", updated.GetSetting().HTTPProtocol)
	assert.Equal(t, "b", updated.Models)
	assert.False(t, updated.GetAutoBan())
}

func TestPersonalChannelRuleValidation(t *testing.T) {
	for name, value := range map[string]string{"key": "secret", "group": "other", "owner_user_id": "8", "priority": "1001", "weight": "-1", "param_override": "[]", "force_format": "yes", "http2_connection_shards": "9"} {
		assert.Error(t, validatePersonalChannelRules(map[string]operation_setting.BYOKFieldRule{name: {Mode: "fixed", Values: []string{value}}}), name)
	}
}

func TestPersonalModelDiscovery(t *testing.T) {
	fetch := system_setting.GetFetchSetting()
	old := *fetch
	fetch.EnableSSRFProtection = false // Only for the isolated TLS test server.
	t.Cleanup(func() { *fetch = old })
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-secret", r.Header.Get("Authorization"))
		if r.URL.Path == "/redirect/v1/models" {
			http.Redirect(w, r, "/v1/models", http.StatusFound)
			return
		}
		assert.Equal(t, "/v1/models", r.URL.Path)
		_, _ = w.Write([]byte(`{"data":[{"id":"m"},{"id":"m"},{"id":"test-secret"},{"id":"one,two"}]}`))
	}))
	defer server.Close()
	ids, err := discoverPersonalModels(t.Context(), server.Client(), server.URL, 1, "test-secret")
	require.NoError(t, err)
	assert.Equal(t, []string{"m"}, ids)
	for _, target := range []string{server.URL + "/redirect", "http://example.com", server.URL + "?q=1"} {
		_, err := discoverPersonalModels(t.Context(), server.Client(), target, 1, "test-secret")
		assert.Error(t, err)
	}
}
