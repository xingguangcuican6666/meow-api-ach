package ratio_setting

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
)

var defaultGroupRatio = map[string]float64{
	"default": 1,
	"vip":     1,
	"svip":    1,
}

var groupRatioMap = types.NewRWMap[string, float64]()

var defaultGroupGroupRatio = map[string]map[string]float64{
	"vip": {
		"edit_this": 0.9,
	},
}

var groupGroupRatioMap = types.NewRWMap[string, map[string]float64]()

var defaultGroupSpecialUsableGroup = map[string]map[string]string{}

// GroupQuotaType values. An empty / unset value keeps the default split
// behavior (free quota first, then paid quota). A set value restricts wallet
// spending in that group to a single quota bucket.
const (
	GroupQuotaTypeDefault = ""
	GroupQuotaTypePaid    = "paid"
	GroupQuotaTypeFree    = "free"
)

var defaultGroupQuotaTypes = map[string]string{}

type GroupRatioSetting struct {
	GroupSpecialUsableGroup *types.RWMap[string, map[string]string] `json:"group_special_usable_group"`
	GroupQuotaTypes         *types.RWMap[string, string]            `json:"group_quota_types"`
}

var groupRatioSetting GroupRatioSetting

func init() {
	groupSpecialUsableGroup := types.NewRWMap[string, map[string]string]()
	groupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)

	groupQuotaTypes := types.NewRWMap[string, string]()
	groupQuotaTypes.AddAll(defaultGroupQuotaTypes)

	groupRatioMap.AddAll(defaultGroupRatio)
	groupGroupRatioMap.AddAll(defaultGroupGroupRatio)

	groupRatioSetting = GroupRatioSetting{
		GroupSpecialUsableGroup: groupSpecialUsableGroup,
		GroupQuotaTypes:         groupQuotaTypes,
	}

	config.GlobalConfig.Register("group_ratio_setting", &groupRatioSetting)
}

func GetGroupRatioSetting() *GroupRatioSetting {
	if groupRatioSetting.GroupSpecialUsableGroup == nil {
		groupRatioSetting.GroupSpecialUsableGroup = types.NewRWMap[string, map[string]string]()
		groupRatioSetting.GroupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)
	}
	if groupRatioSetting.GroupQuotaTypes == nil {
		groupRatioSetting.GroupQuotaTypes = types.NewRWMap[string, string]()
		groupRatioSetting.GroupQuotaTypes.AddAll(defaultGroupQuotaTypes)
	}
	return &groupRatioSetting
}

func GetGroupRatioCopy() map[string]float64 {
	return groupRatioMap.ReadAll()
}

// ContainsGroupRatio reports whether a group name has a usable ratio. BYOK
// personal groups (byok_<userId>) are never stored in the admin ratio map —
// they are provisioned per user — so they are recognized by name and priced by
// the BYOK setting's own ratio. Without this branch every token pinned to a
// personal group would be rejected as a deprecated group in TokenAuth.
func ContainsGroupRatio(name string) bool {
	if operation_setting.IsBYOKGroup(name) {
		return true
	}
	_, ok := groupRatioMap.Get(name)
	return ok
}

func GroupRatio2JSONString() string {
	return groupRatioMap.MarshalJSONString()
}

func UpdateGroupRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonString(groupRatioMap, jsonStr)
}

func GetGroupRatio(name string) float64 {
	// BYOK personal groups are provisioned per user instead of living in the
	// admin ratio map; their price comes from the BYOK setting. Charging paths
	// (pre-consume, settlement, task billing) all call this function with the
	// request's using group, so resolving it here keeps them consistent.
	if ratio, ok := operation_setting.GetBYOKGroupRatio(name); ok {
		return ratio
	}
	ratio, ok := groupRatioMap.Get(name)
	if !ok {
		common.SysLog("group ratio not found: " + name)
		return 1
	}
	return ratio
}

func GetGroupGroupRatio(userGroup, usingGroup string) (float64, bool) {
	gp, ok := groupGroupRatioMap.Get(userGroup)
	if !ok {
		return -1, false
	}
	ratio, ok := gp[usingGroup]
	if !ok {
		return -1, false
	}
	return ratio, true
}

func GroupGroupRatio2JSONString() string {
	return groupGroupRatioMap.MarshalJSONString()
}

func UpdateGroupGroupRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonString(groupGroupRatioMap, jsonStr)
}

func ParseGroupRatioJSONString(jsonStr string) (map[string]float64, error) {
	groupRatios := make(map[string]float64)
	if err := common.UnmarshalJsonStr(jsonStr, &groupRatios); err != nil {
		return nil, err
	}
	if groupRatios == nil {
		return nil, errors.New("group ratio must be a JSON object")
	}
	return groupRatios, nil
}

func CheckGroupRatio(jsonStr string) error {
	checkGroupRatio, err := ParseGroupRatioJSONString(jsonStr)
	if err != nil {
		return err
	}
	for name, ratio := range checkGroupRatio {
		if ratio < 0 {
			return errors.New("group ratio must be not less than 0: " + name)
		}
	}
	return nil
}

// NormalizeGroupQuotaType trims and lowercases a configured quota type and
// reports whether it is one of the supported values.
func NormalizeGroupQuotaType(value string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case GroupQuotaTypeDefault, GroupQuotaTypePaid, GroupQuotaTypeFree:
		return normalized, true
	default:
		return "", false
	}
}

// ParseGroupQuotaTypesJSONString parses and validates a group quota type map.
// Empty values are dropped so the stored map only contains restrictions.
func ParseGroupQuotaTypesJSONString(jsonStr string) (map[string]string, error) {
	raw := make(map[string]string)
	if strings.TrimSpace(jsonStr) == "" {
		return raw, nil
	}
	if err := common.UnmarshalJsonStr(jsonStr, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("group quota types must be a JSON object")
	}
	normalized := make(map[string]string, len(raw))
	for group, value := range raw {
		name := strings.TrimSpace(group)
		if name == "" {
			return nil, errors.New("group quota types contain an empty group name")
		}
		quotaType, ok := NormalizeGroupQuotaType(value)
		if !ok {
			return nil, fmt.Errorf("group quota type of %q must be \"paid\" or \"free\"", name)
		}
		if quotaType != GroupQuotaTypeDefault {
			normalized[name] = quotaType
		}
	}
	return normalized, nil
}

func CheckGroupQuotaTypes(jsonStr string) error {
	_, err := ParseGroupQuotaTypesJSONString(jsonStr)
	return err
}

// UpdateGroupQuotaTypesByJSONString validates and applies the group quota type
// map. Invalid input leaves the previous configuration untouched.
func UpdateGroupQuotaTypesByJSONString(jsonStr string) error {
	normalized, err := ParseGroupQuotaTypesJSONString(jsonStr)
	if err != nil {
		return err
	}
	setting := GetGroupRatioSetting()
	setting.GroupQuotaTypes.Clear()
	setting.GroupQuotaTypes.AddAll(normalized)
	return nil
}

// GetGroupQuotaType returns the quota bucket restriction configured for a group.
// Empty means the default free-first split.
func GetGroupQuotaType(group string) string {
	setting := GetGroupRatioSetting()
	if setting.GroupQuotaTypes == nil {
		return GroupQuotaTypeDefault
	}
	value, ok := setting.GroupQuotaTypes.Get(group)
	if !ok {
		return GroupQuotaTypeDefault
	}
	quotaType, ok := NormalizeGroupQuotaType(value)
	if !ok {
		return GroupQuotaTypeDefault
	}
	return quotaType
}

// GetGroupQuotaTypesCopy returns a copy of the configured map, optionally
// limited to the provided groups. A nil filter returns every entry.
func GetGroupQuotaTypesCopy(groups []string) map[string]string {
	setting := GetGroupRatioSetting()
	if setting.GroupQuotaTypes == nil {
		return map[string]string{}
	}
	all := setting.GroupQuotaTypes.ReadAll()
	if groups == nil {
		return all
	}
	filtered := make(map[string]string, len(groups))
	for _, group := range groups {
		if value, ok := all[group]; ok {
			filtered[group] = value
		}
	}
	return filtered
}

// GroupQuotaTypesJSONString serializes the configured quota types for storage.
func GroupQuotaTypesJSONString() string {
	return GetGroupRatioSetting().GroupQuotaTypes.MarshalJSONString()
}

// ValidateGroupQuotaTypes checks a map form used by settings tests and callers
// that already decoded JSON themselves.
func ValidateGroupQuotaTypes(values map[string]string) error {
	if values == nil {
		return nil
	}
	groups := make([]string, 0, len(values))
	for group := range values {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	for _, group := range groups {
		if _, ok := NormalizeGroupQuotaType(values[group]); !ok {
			return fmt.Errorf("group quota type of %q must be \"paid\" or \"free\"", group)
		}
	}
	return nil
}
