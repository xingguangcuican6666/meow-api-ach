package model

import (
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	ErrInvalidUserQuotaAdjustment = errors.New("invalid user quota adjustment")
	ErrUserQuotaPermission        = errors.New("cannot adjust quota for this user role")
)

// UserQuotaAdjustment is the immutable database snapshot of a committed manual
// adjustment. Pending relay deductions in the quota cache are not part of it.
type UserQuotaAdjustment struct {
	UserID   int
	Username string
	Before   int
	After    int
}

// AdjustUserQuota adjusts the wallet total. An increase is granted to the free
// bucket and a decrease is taken free-first, so the operator only controls the
// total.
func AdjustUserQuota(userID, operatorRole int, mode string, value int) (*UserQuotaAdjustment, error) {
	return AdjustUserQuotaByKind(userID, operatorRole, mode, value, "")
}

// AdjustUserQuotaByKind adjusts the wallet total while targeting one quota
// bucket. kind is "" (default free bucket / free-first split), UserQuotaPaid
// or UserQuotaFree. For add/subtract the whole change lands in the selected
// bucket; for override the delta from the current total is applied to the
// selected bucket so users.quota always equals paid + free.
func AdjustUserQuotaByKind(userID, operatorRole int, mode string, value int, kind string) (*UserQuotaAdjustment, error) {
	if userID <= 0 || (mode != "add" && mode != "subtract" && mode != "override") {
		return nil, ErrInvalidUserQuotaAdjustment
	}
	kind, ok := normalizeUserQuotaKind(kind)
	if !ok {
		return nil, ErrInvalidUserQuotaAdjustment
	}
	if mode != "override" && value <= 0 {
		return nil, ErrInvalidUserQuotaAdjustment
	}
	if value > common.MaxWalletQuota || value < -common.MaxWalletQuota {
		return nil, ErrWalletQuotaLimitExceeded
	}

	var adjustment UserQuotaAdjustment
	var cacheBuckets []UserQuotaBucket
	cacheSign := 1
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole != common.RoleRootUser && operatorRole <= user.Role {
			return ErrUserQuotaPermission
		}
		if user.Quota > common.MaxWalletQuota || user.Quota < -common.MaxWalletQuota {
			return ErrWalletQuotaLimitExceeded
		}
		quota := decimal.NewFromInt(int64(value))
		switch mode {
		case "add":
			quota = decimal.NewFromInt(int64(user.Quota)).Add(quota)
		case "subtract":
			quota = decimal.NewFromInt(int64(user.Quota)).Sub(quota)
		case "override":
			// With a bucket selected, override replaces that bucket's amount and
			// keeps the other bucket, so the total is their sum.
			if kind == UserQuotaPaid || kind == UserQuotaFree {
				paid := decimal.NewFromInt(int64(user.PaidQuota))
				free := decimal.NewFromInt(int64(user.FreeQuota))
				if kind == UserQuotaPaid {
					paid = decimal.NewFromInt(int64(value))
				} else {
					free = decimal.NewFromInt(int64(value))
				}
				quota = paid.Add(free)
			}
		}
		after, err := common.WalletQuotaFromDecimalStrict(quota)
		if err != nil {
			return ErrWalletQuotaLimitExceeded
		}
		// An unchanged override is a successful operation, including on MySQL
		// configurations that count only changed rows in RowsAffected.
		if after != user.Quota {
			delta := after - user.Quota
			if kind == UserQuotaPaid || kind == UserQuotaFree {
				if delta > 0 {
					cacheBuckets = []UserQuotaBucket{{Kind: kind, Amount: delta}}
					cacheSign = 1
				} else {
					cacheBuckets = []UserQuotaBucket{{Kind: kind, Amount: -delta}}
					cacheSign = -1
				}
			} else if delta > 0 {
				// Manual adjustments are free quota: an increase is granted to the
				// free bucket, a decrease is taken free-first, and both keep
				// users.quota equal to paid + free.
				cacheBuckets = []UserQuotaBucket{{Kind: UserQuotaFree, Amount: delta}}
				cacheSign = 1
			} else {
				cacheBuckets = SplitUserQuotaDebit(-delta, user.FreeQuota)
				cacheSign = -1
			}
			result := tx.Model(&User{}).Where("id = ?", userID).Updates(userQuotaBucketFields(cacheSign, cacheBuckets))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
		}
		adjustment = UserQuotaAdjustment{UserID: user.Id, Username: user.Username, Before: user.Quota, After: after}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Apply only the committed bucket difference, preserving outstanding
	// reservations.
	if adjustment.After != adjustment.Before {
		if err := cacheApplyUserQuotaBuckets(userID, cacheBuckets, cacheSign); err != nil {
			common.SysError(fmt.Sprintf("failed to sync manual quota adjustment for user %d: %s", userID, err))
		}
	}
	return &adjustment, nil
}
