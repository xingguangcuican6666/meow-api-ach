package model

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"github.com/bytedance/gopkg/util/gopool"
	"gorm.io/gorm"
)

// The wallet balance is kept in two buckets: paid quota funded by money
// (top-ups, redemption codes, balance purchases) and free quota funded by
// check-in, gifts and administrator grants. users.quota always equals
// paid_quota + free_quota so every existing balance check and display keeps
// working, while the two buckets stay separately auditable. Every mutation
// moves users.quota and the matching bucket columns in the same UPDATE.
const (
	UserQuotaPaid = "paid"
	UserQuotaFree = "free"
)

// UserQuotaBucket is one bucket amount of a wallet debit or credit.
type UserQuotaBucket struct {
	Kind   string
	Amount int
}

func (b UserQuotaBucket) isPaid() bool {
	return b.Kind == UserQuotaPaid
}

func userQuotaBucketsTotal(buckets []UserQuotaBucket) int {
	total := 0
	for _, bucket := range buckets {
		total += bucket.Amount
	}
	return total
}

// normalizeUserQuotaBuckets drops empty buckets and rejects invalid ones.
func normalizeUserQuotaBuckets(buckets []UserQuotaBucket) ([]UserQuotaBucket, error) {
	result := make([]UserQuotaBucket, 0, len(buckets))
	for _, bucket := range buckets {
		if bucket.Kind != UserQuotaPaid && bucket.Kind != UserQuotaFree {
			return nil, errors.New("invalid user quota bucket")
		}
		if bucket.Amount < 0 {
			return nil, errors.New("quota bucket amount cannot be negative")
		}
		if bucket.Amount == 0 {
			continue
		}
		result = append(result, bucket)
	}
	return result, nil
}

// userQuotaBucketFields converts bucket amounts into column updates; sign is
// +1 for a credit and -1 for a debit.
func userQuotaBucketFields(sign int, buckets []UserQuotaBucket) map[string]any {
	paid := 0
	free := 0
	for _, bucket := range buckets {
		if bucket.isPaid() {
			paid += sign * bucket.Amount
		} else {
			free += sign * bucket.Amount
		}
	}
	updates := make(map[string]any, 3)
	if paid != 0 {
		updates["paid_quota"] = gorm.Expr("paid_quota + ?", paid)
	}
	if free != 0 {
		updates["free_quota"] = gorm.Expr("free_quota + ?", free)
	}
	if paid+free != 0 {
		updates["quota"] = gorm.Expr("quota + ?", paid+free)
	}
	return updates
}

// SplitUserQuotaDebit decides which buckets a wallet deduction of quota draws
// from: free quota is spent first and paid quota covers the remainder, so a
// request never has to know which bucket funded it. The returned buckets sum
// to quota.
func SplitUserQuotaDebit(quota int, freeQuota int) []UserQuotaBucket {
	if quota <= 0 {
		return nil
	}
	if freeQuota < 0 {
		freeQuota = 0
	}
	freeSpent := min(quota, freeQuota)
	buckets := make([]UserQuotaBucket, 0, 2)
	if freeSpent > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaFree, Amount: freeSpent})
	}
	if paidSpent := quota - freeSpent; paidSpent > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaPaid, Amount: paidSpent})
	}
	return buckets
}

// FormatUserQuotaBuckets renders the paid/free split for durable task state,
// e.g. "paid=100,free=20", so a later refund restores the same buckets. An
// empty split yields an empty string, the same state ParseUserQuotaBuckets
// reads back as no buckets.
func FormatUserQuotaBuckets(buckets []UserQuotaBucket) string {
	paid := 0
	free := 0
	for _, bucket := range buckets {
		if bucket.isPaid() {
			paid += bucket.Amount
		} else {
			free += bucket.Amount
		}
	}
	if paid == 0 && free == 0 {
		return ""
	}
	return "paid=" + strconv.Itoa(paid) + ",free=" + strconv.Itoa(free)
}

// ParseUserQuotaBuckets restores a split saved by FormatUserQuotaBuckets.
// Unreadable or negative values yield no buckets so the caller falls back to
// the current wallet split.
func ParseUserQuotaBuckets(raw string) []UserQuotaBucket {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	paid := 0
	free := 0
	for part := range strings.SplitSeq(raw, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return nil
		}
		amount, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || amount < 0 {
			return nil
		}
		switch strings.TrimSpace(key) {
		case "paid":
			paid = amount
		case "free":
			free = amount
		default:
			return nil
		}
	}
	buckets := make([]UserQuotaBucket, 0, 2)
	if paid > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaPaid, Amount: paid})
	}
	if free > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaFree, Amount: free})
	}
	return buckets
}

// cacheApplyUserQuotaBuckets moves a committed bucket delta into the user
// cache hash. It validates Id/CacheSchema/Quota like the other quota scripts
// and only touches PaidQuota/FreeQuota when the hash holds them, so an older
// hash without bucket fields is never turned into a partial one.
func cacheApplyUserQuotaBuckets(userId int, buckets []UserQuotaBucket, sign int) error {
	if !common.RedisEnabled {
		return nil
	}
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil {
		return err
	}
	if len(buckets) == 0 {
		return nil
	}
	paid := 0
	free := 0
	for _, bucket := range buckets {
		if bucket.isPaid() {
			paid += sign * bucket.Amount
		} else {
			free += sign * bucket.Amount
		}
	}
	const script = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[3])
  or tonumber(redis.call('HGET', KEYS[1], 'CacheSchema') or '0') ~= tonumber(ARGV[4])
  or redis.call('HEXISTS', KEYS[1], 'Quota') == 0 then
  return -1
end
local paid = tonumber(ARGV[1])
local free = tonumber(ARGV[2])
-- HINCRBY takes int64 strings, so the total moves as two separate integer
-- deltas instead of one Lua sum that would round above 2^53.
if paid ~= 0 then
  redis.call('HINCRBY', KEYS[1], 'Quota', ARGV[1])
end
if free ~= 0 then
  redis.call('HINCRBY', KEYS[1], 'Quota', ARGV[2])
end
if redis.call('HEXISTS', KEYS[1], 'PaidQuota') == 1 and redis.call('HEXISTS', KEYS[1], 'FreeQuota') == 1 then
  if paid ~= 0 then
    redis.call('HINCRBY', KEYS[1], 'PaidQuota', ARGV[1])
  end
  if free ~= 0 then
    redis.call('HINCRBY', KEYS[1], 'FreeQuota', ARGV[2])
  end
end
return 1`
	result, err := common.RDB.Eval(context.Background(), script,
		[]string{getUserCacheKey(userId)}, paid, free, userId, userCacheSchemaVersion).Int()
	if err != nil {
		return err
	}
	if result != 1 {
		return fmt.Errorf("user quota cache is stale")
	}
	return nil
}

// DeductUserQuotaBuckets debits the given buckets from the wallet in one
// update. A debit may leave a bucket negative (wallet debt), mirroring
// DecreaseUserQuota.
func DeductUserQuotaBuckets(id int, buckets []UserQuotaBucket) error {
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil || len(buckets) == 0 {
		return err
	}
	if err := DB.Model(&User{}).Where("id = ?", id).Updates(userQuotaBucketFields(-1, buckets)).Error; err != nil {
		return err
	}
	gopool.Go(func() {
		if err := cacheApplyUserQuotaBuckets(id, buckets, -1); err != nil {
			common.SysLog("failed to decrease user quota: " + err.Error())
		}
	})
	return nil
}

// DeductUserQuotaWithSplit debits quota from the wallet and reports which
// buckets funded it. When the buckets are known (a refund of an earlier
// deduction) they are spent exactly; otherwise the current balance decides,
// free quota first.
func DeductUserQuotaWithSplit(id int, quota int, buckets []UserQuotaBucket) ([]UserQuotaBucket, error) {
	return debitUserQuotaWithSplit(DB, id, quota, buckets)
}

// DebitUserQuotaTx debits quota free-first inside the caller's transaction and
// reports the buckets it charged. The caller applies the cache delta after
// the transaction commits.
func DebitUserQuotaTx(tx *gorm.DB, id int, quota int) ([]UserQuotaBucket, error) {
	return debitUserQuotaWithSplit(tx, id, quota, nil)
}

// CreditUserQuotaBucketsTx credits the buckets inside the caller's transaction
// and reports the total credited. The caller applies the cache delta after
// the transaction commits.
func CreditUserQuotaBucketsTx(tx *gorm.DB, id int, buckets []UserQuotaBucket) (int, error) {
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil {
		return 0, err
	}
	if len(buckets) == 0 {
		return 0, nil
	}
	total := userQuotaBucketsTotal(buckets)
	if err := common.ValidateWalletQuota(total); err != nil {
		return 0, err
	}
	if err := increaseUserQuotaBucketsTx(tx, id, buckets, total); err != nil {
		return 0, err
	}
	return total, nil
}

// CreditUserQuotaBuckets credits quota into the given buckets outside a
// transaction. It is the non-transactional counterpart of
// CreditUserQuotaBucketsTx for refunds that must restore an exact split.
func CreditUserQuotaBuckets(id int, buckets []UserQuotaBucket, total int) error {
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil {
		return err
	}
	if len(buckets) == 0 {
		return nil
	}
	if total != userQuotaBucketsTotal(buckets) {
		total = userQuotaBucketsTotal(buckets)
	}
	if err := common.ValidateWalletQuota(total); err != nil {
		return err
	}
	if err := increaseUserQuotaBuckets(id, buckets, total); err != nil {
		return err
	}
	gopool.Go(func() {
		if err := cacheApplyUserQuotaBuckets(id, buckets, 1); err != nil {
			common.SysLog("failed to increase user quota: " + err.Error())
		}
	})
	return nil
}

// ApplyUserQuotaBucketsCache applies a committed bucket delta to the user
// cache. It is best effort: a stale or missing hash hydrates from the
// database on the next read.
func ApplyUserQuotaBucketsCache(id int, buckets []UserQuotaBucket, sign int) {
	if err := cacheApplyUserQuotaBuckets(id, buckets, sign); err != nil {
		common.SysLog("failed to apply user quota cache delta: " + err.Error())
	}
}

func debitUserQuotaWithSplit(db *gorm.DB, id int, quota int, buckets []UserQuotaBucket) ([]UserQuotaBucket, error) {
	if quota < 0 {
		return nil, errors.New("quota 不能为负数！")
	}
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil {
		return nil, err
	}
	if quota == 0 {
		return buckets, nil
	}
	if len(buckets) == 0 {
		var user User
		if err := db.Select("free_quota").Where("id = ?", id).First(&user).Error; err != nil {
			return nil, err
		}
		buckets = SplitUserQuotaDebit(quota, user.FreeQuota)
	}
	if err := db.Model(&User{}).Where("id = ?", id).Updates(userQuotaBucketFields(-1, buckets)).Error; err != nil {
		return nil, err
	}
	return buckets, nil
}

// DebitUserQuota splits a non-atomic wallet deduction free-first and reports
// the buckets it charged.
func DebitUserQuota(id int, quota int) ([]UserQuotaBucket, error) {
	return DeductUserQuotaWithSplit(id, quota, nil)
}

// queueUserQuotaDebitBatch queues a batch-mode wallet debit. The split is read
// from the database snapshot; queued bucket deltas may shift it, but the total
// (users.quota) and each bucket always move by the same amount they are
// refunded with later.
func queueUserQuotaDebitBatch(id int, quota int) error {
	var user User
	if err := DB.Select("free_quota").Where("id = ?", id).First(&user).Error; err != nil {
		return err
	}
	buckets := SplitUserQuotaDebit(quota, user.FreeQuota)
	addNewRecord(BatchUpdateTypeUserQuota, id, -quota)
	for _, bucket := range buckets {
		batchType := BatchUpdateTypeUserFreeQuota
		if bucket.isPaid() {
			batchType = BatchUpdateTypeUserPaidQuota
		}
		addNewRecord(batchType, id, -bucket.Amount)
	}
	gopool.Go(func() {
		if err := cacheApplyUserQuotaBuckets(id, buckets, -1); err != nil {
			common.SysLog("failed to decrease user quota: " + err.Error())
		}
	})
	return nil
}

// IncreaseUserQuotaByBucket credits quota into one bucket of the wallet.
func IncreaseUserQuotaByBucket(id int, quota int, kind string, db bool) error {
	return creditUserQuotaBuckets(id, []UserQuotaBucket{{Kind: kind, Amount: quota}}, db)
}

func creditUserQuotaBuckets(id int, buckets []UserQuotaBucket, db bool) error {
	buckets, err := normalizeUserQuotaBuckets(buckets)
	if err != nil {
		return err
	}
	if len(buckets) == 0 {
		return nil
	}
	total := userQuotaBucketsTotal(buckets)
	if err := common.ValidateWalletQuota(total); err != nil {
		return err
	}
	if !db && common.BatchUpdateEnabled {
		for _, bucket := range buckets {
			batchType := BatchUpdateTypeUserFreeQuota
			if bucket.isPaid() {
				batchType = BatchUpdateTypeUserPaidQuota
			}
			addNewRecord(batchType, id, bucket.Amount)
			addNewRecord(BatchUpdateTypeUserQuota, id, bucket.Amount)
		}
		gopool.Go(func() {
			if err := cacheApplyUserQuotaBuckets(id, buckets, 1); err != nil {
				common.SysLog("failed to increase user quota: " + err.Error())
			}
		})
		return nil
	}
	if err := increaseUserQuotaBuckets(id, buckets, total); err != nil {
		return err
	}
	gopool.Go(func() {
		if err := cacheApplyUserQuotaBuckets(id, buckets, 1); err != nil {
			common.SysLog("failed to increase user quota: " + err.Error())
		}
	})
	return nil
}

func increaseUserQuotaBuckets(id int, buckets []UserQuotaBucket, total int) error {
	return increaseUserQuotaBucketsTx(DB, id, buckets, total)
}

func increaseUserQuotaBucketsTx(tx *gorm.DB, id int, buckets []UserQuotaBucket, total int) error {
	result := tx.Model(&User{}).
		Where("id = ? AND quota <= ?", id, common.MaxWalletQuota-total).
		Updates(userQuotaBucketFields(1, buckets))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}
	var count int64
	if err := tx.Model(&User{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	return ErrWalletQuotaLimitExceeded
}
