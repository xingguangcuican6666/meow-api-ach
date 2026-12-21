package model

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

var (
	// ErrUserQuotaBatchEmpty is returned when a batch names no target.
	ErrUserQuotaBatchEmpty = errors.New("no user selected")
	// ErrUserQuotaBatchTooLarge is returned when a batch exceeds the limit.
	ErrUserQuotaBatchTooLarge = fmt.Errorf("a batch quota adjustment accepts at most %d users", subscriptionBatchMax)
)

// Failure reasons carry a stable identifier so the dashboard can translate
// them; the raw error text stays server-side.
const (
	UserQuotaBatchFailureInvalid    = "invalid_parameters"
	UserQuotaBatchFailurePermission = "permission_denied"
	UserQuotaBatchFailureNotFound   = "target_not_found"
	UserQuotaBatchFailureLimit      = "quota_limit_exceeded"
	UserQuotaBatchFailureDatabase   = "database_error"
)

// UserQuotaBatchItemOutcome reports what happened to one user of a batch. A
// failed entry carries a stable failure reason instead of a sentence, because
// the message is rendered in the operator's language by the dashboard.
type UserQuotaBatchItemOutcome struct {
	UserId   int    `json:"user_id"`
	Username string `json:"username,omitempty"`
	Ok       bool   `json:"ok"`
	Message  string `json:"message,omitempty"`
	Before   int    `json:"before,omitempty"`
	After    int    `json:"after,omitempty"`
}

// UserQuotaBatchResult summarizes a batch quota adjustment.
type UserQuotaBatchResult struct {
	Requested int                         `json:"requested"`
	Succeeded int                         `json:"succeeded"`
	Failed    int                         `json:"failed"`
	Items     []UserQuotaBatchItemOutcome `json:"items"`
}

// dedupeUserIDs keeps the first occurrence of each id. Repeated ids in one
// batch would otherwise apply an add/subtract twice to the same user.
func dedupeUserIDs(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	unique := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}

// BatchAdjustUserQuota applies one adjustment to every selected user. Each
// user is its own transaction, so a failure on one target does not roll back
// the others and the caller can report the exact partial result.
func BatchAdjustUserQuota(userIDs []int, operatorRole int, mode string, value int, kind string) (*UserQuotaBatchResult, error) {
	ids := dedupeUserIDs(userIDs)
	if len(ids) == 0 {
		return nil, ErrUserQuotaBatchEmpty
	}
	if len(ids) > subscriptionBatchMax {
		return nil, ErrUserQuotaBatchTooLarge
	}
	result := &UserQuotaBatchResult{Requested: len(ids), Items: make([]UserQuotaBatchItemOutcome, 0, len(ids))}
	for _, userID := range ids {
		outcome := UserQuotaBatchItemOutcome{UserId: userID}
		adjustment, err := AdjustUserQuotaByKind(userID, operatorRole, mode, value, kind)
		if err != nil {
			outcome.Message = userQuotaBatchFailureReason(err)
			result.Failed++
		} else {
			outcome.Ok = true
			outcome.Username = adjustment.Username
			outcome.Before = adjustment.Before
			outcome.After = adjustment.After
			result.Succeeded++
		}
		result.Items = append(result.Items, outcome)
	}
	return result, nil
}

func userQuotaBatchFailureReason(err error) string {
	switch {
	case errors.Is(err, ErrInvalidUserQuotaAdjustment):
		return UserQuotaBatchFailureInvalid
	case errors.Is(err, ErrUserQuotaPermission):
		return UserQuotaBatchFailurePermission
	case errors.Is(err, ErrWalletQuotaLimitExceeded):
		return UserQuotaBatchFailureLimit
	case errors.Is(err, gorm.ErrRecordNotFound):
		return UserQuotaBatchFailureNotFound
	default:
		return UserQuotaBatchFailureDatabase
	}
}
