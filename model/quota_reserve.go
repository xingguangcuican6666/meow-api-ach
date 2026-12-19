package model

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type cacheQuotaResult int

const (
	cacheQuotaInsufficient cacheQuotaResult = iota
	cacheQuotaOK
	cacheQuotaMiss
)

// userQuotaReserveScript deducts a wallet reservation from the cached
// snapshot, spending free quota before paid quota unless the group restricts
// the wallet to one bucket (ARGV[4] = "paid" or "free"). It returns {-1} for a
// stale hash, {0} when the cached balance cannot cover the amount, and
// {1, paidSpent} when the reservation succeeded; the free part is
// amount - paidSpent.
const userQuotaReserveScript = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or tonumber(redis.call('HGET', KEYS[1], 'CacheSchema') or '0') ~= tonumber(ARGV[3])
  or redis.call('HEXISTS', KEYS[1], 'Quota') == 0
  or redis.call('HEXISTS', KEYS[1], 'PaidQuota') == 0
  or redis.call('HEXISTS', KEYS[1], 'FreeQuota') == 0 then
  return {-1}
end
local amount = tonumber(ARGV[1])
local kind = ARGV[4] or ''
local quota = tonumber(redis.call('HGET', KEYS[1], 'Quota'))
if quota == nil or quota < amount then
  return {0}
end
local paid = tonumber(redis.call('HGET', KEYS[1], 'PaidQuota')) or 0
local free = tonumber(redis.call('HGET', KEYS[1], 'FreeQuota')) or 0
local freeSpent = 0
if kind == 'free' then
  if free < amount then
    return {0}
  end
  freeSpent = amount
elseif kind == 'paid' then
  if paid < amount then
    return {0}
  end
elseif free > 0 then
  freeSpent = math.min(free, amount)
end
local paidSpent = amount - freeSpent
redis.call('HINCRBY', KEYS[1], 'Quota', -amount)
if freeSpent > 0 then
  redis.call('HINCRBY', KEYS[1], 'FreeQuota', -freeSpent)
end
if paidSpent > 0 then
  redis.call('HINCRBY', KEYS[1], 'PaidQuota', -paidSpent)
end
return {1, paidSpent}`

// userQuotaDeltaScript applies a total-only cache delta (used when the caller
// does not know bucket amounts); it is kept for compatibility and rejects a
// hash without bucket fields so callers never mix untyped and bucket deltas.
const userQuotaDeltaScript = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or tonumber(redis.call('HGET', KEYS[1], 'CacheSchema') or '0') ~= tonumber(ARGV[3])
  or redis.call('HEXISTS', KEYS[1], 'Quota') == 0 then
  return -1
end
redis.call('HINCRBY', KEYS[1], 'Quota', ARGV[1])
return 1`

const tokenQuotaReserveScript = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or redis.call('HEXISTS', KEYS[1], 'RemainQuota') == 0
  or redis.call('HEXISTS', KEYS[1], 'UsedQuota') == 0 then
  return -1
end
local remain = tonumber(redis.call('HGET', KEYS[1], 'RemainQuota'))
if remain == nil or remain < tonumber(ARGV[1]) then
  return 0
end
redis.call('HINCRBY', KEYS[1], 'RemainQuota', -tonumber(ARGV[1]))
redis.call('HINCRBY', KEYS[1], 'UsedQuota', tonumber(ARGV[1]))
redis.call('HSET', KEYS[1], 'AccessedTime', ARGV[3])
return 1`

const tokenQuotaDeltaScript = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or redis.call('HEXISTS', KEYS[1], 'RemainQuota') == 0
  or redis.call('HEXISTS', KEYS[1], 'UsedQuota') == 0 then
  return -1
end
redis.call('HINCRBY', KEYS[1], 'RemainQuota', tonumber(ARGV[1]))
redis.call('HINCRBY', KEYS[1], 'UsedQuota', -tonumber(ARGV[1]))
redis.call('HSET', KEYS[1], 'AccessedTime', ARGV[3])
return 1`

func quotaResultFromLua(result int, err error) (cacheQuotaResult, error) {
	if err != nil {
		return cacheQuotaMiss, err
	}
	switch result {
	case 1:
		return cacheQuotaOK, nil
	case 0:
		return cacheQuotaInsufficient, nil
	default:
		return cacheQuotaMiss, nil
	}
}

func cacheTryReserveUserQuota(userID int, amount int64, kind string) (cacheQuotaResult, int, error) {
	reply, err := common.RDB.Eval(context.Background(), userQuotaReserveScript,
		[]string{getUserCacheKey(userID)}, amount, userID, userCacheSchemaVersion, kind).Slice()
	if err != nil {
		return cacheQuotaMiss, 0, err
	}
	code, paid, err := parseUserQuotaReserveReply(reply)
	if err != nil {
		return cacheQuotaMiss, 0, err
	}
	switch code {
	case 1:
		return cacheQuotaOK, paid, nil
	case 0:
		return cacheQuotaInsufficient, 0, nil
	default:
		return cacheQuotaMiss, 0, nil
	}
}

func parseUserQuotaReserveReply(reply []any) (int, int, error) {
	if len(reply) == 0 {
		return -1, 0, nil
	}
	code, err := luaReplyInt(reply[0])
	if err != nil {
		return 0, 0, err
	}
	paid := 0
	if len(reply) > 1 {
		paid, err = luaReplyInt(reply[1])
		if err != nil {
			return 0, 0, err
		}
	}
	return code, paid, nil
}

func luaReplyInt(v any) (int, error) {
	switch n := v.(type) {
	case int64:
		return int(n), nil
	case int:
		return n, nil
	case string:
		parsed, err := strconv.Atoi(n)
		if err != nil {
			return 0, fmt.Errorf("invalid lua integer reply: %w", err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("invalid lua integer reply type %T", v)
	}
}

func cacheApplyUserQuotaDelta(userID int, delta int64) (cacheQuotaResult, error) {
	result, err := common.RDB.Eval(context.Background(), userQuotaDeltaScript,
		[]string{getUserCacheKey(userID)}, delta, userID, userCacheSchemaVersion).Int()
	return quotaResultFromLua(result, err)
}

func cacheTryReserveTokenQuota(id int, key string, amount int64) (cacheQuotaResult, error) {
	result, err := common.RDB.Eval(context.Background(), tokenQuotaReserveScript,
		[]string{getTokenCacheKey(key)}, amount, id, common.GetTimestamp()).Int()
	return quotaResultFromLua(result, err)
}

func cacheApplyTokenQuotaDelta(id int, key string, delta int64) (cacheQuotaResult, error) {
	result, err := common.RDB.Eval(context.Background(), tokenQuotaDeltaScript,
		[]string{getTokenCacheKey(key)}, delta, id, common.GetTimestamp()).Int()
	return quotaResultFromLua(result, err)
}

// persistUserQuotaDelta 把已在缓存侧预扣成功的增量落库；批量模式下入队，
// 直写模式下要求行存在（用户已删除时报错，交由调用方补偿缓存）。
func persistUserQuotaDelta(id int, delta int) error {
	if common.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeUserQuota, id, delta)
		return nil
	}
	result := DB.Model(&User{}).Where("id = ?", id).Update("quota", gorm.Expr("quota + ?", delta))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// persistUserQuotaBucketDelta 落库一次已完成的桶扣减。批量模式下把总量与
// 两个桶分别入队，由 batchUpdate 在同一 UPDATE 里合并写入。
func persistUserQuotaBucketDelta(id int, buckets []UserQuotaBucket) error {
	if len(buckets) == 0 {
		return nil
	}
	total := userQuotaBucketsTotal(buckets)
	if common.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeUserQuota, id, -total)
		for _, bucket := range buckets {
			batchType := BatchUpdateTypeUserFreeQuota
			if bucket.isPaid() {
				batchType = BatchUpdateTypeUserPaidQuota
			}
			addNewRecord(batchType, id, -bucket.Amount)
		}
		return nil
	}
	result := DB.Model(&User{}).Where("id = ?", id).Updates(userQuotaBucketFields(-1, buckets))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func persistTokenQuotaDelta(id int, delta int) error {
	if common.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeTokenQuota, id, delta)
		return nil
	}
	result := DB.Model(&Token{}).Where("id = ?", id).Updates(
		map[string]any{
			"remain_quota":  gorm.Expr("remain_quota + ?", delta),
			"used_quota":    gorm.Expr("used_quota - ?", delta),
			"accessed_time": common.GetTimestamp(),
		},
	)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// reserveUserQuotaDB deducts free-first without Redis. The split is computed
// from free_quota and guarded by that value in the UPDATE, so a concurrent
// debit that changed the split simply retries against the new balance. A
// non-empty kind restricts the debit to that single bucket.
func reserveUserQuotaDB(id int, quota int, kind string) ([]UserQuotaBucket, bool, error) {
	for range 3 {
		var user User
		if err := DB.Select("free_quota", "paid_quota").Where("id = ?", id).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, nil
			}
			return nil, false, err
		}
		buckets := SplitUserQuotaDebitForKind(quota, user.FreeQuota, user.PaidQuota, kind)
		query := DB.Model(&User{}).Where("id = ? AND quota >= ? AND free_quota = ?", id, quota, user.FreeQuota)
		if kind != "" {
			if len(buckets) == 0 {
				return nil, false, nil
			}
			column := "free_quota"
			if kind == UserQuotaPaid {
				column = "paid_quota"
			}
			query = query.Where(column+" >= ?", quota)
		}
		result := query.Updates(userQuotaBucketFields(-1, buckets))
		if result.Error != nil {
			return nil, false, result.Error
		}
		if result.RowsAffected == 1 {
			return buckets, true, nil
		}
	}
	return nil, false, nil
}

func reserveTokenQuotaDB(id int, quota int) (bool, error) {
	result := DB.Model(&Token{}).
		Where("id = ? AND remain_quota >= ?", id, quota).
		Updates(map[string]any{
			"remain_quota":  gorm.Expr("remain_quota - ?", quota),
			"used_quota":    gorm.Expr("used_quota + ?", quota),
			"accessed_time": common.GetTimestamp(),
		})
	return result.RowsAffected == 1, result.Error
}

// TryReserveUserQuota atomically checks and deducts a user's wallet quota.
// 缓存命中时以缓存余额为准（避免批量模式下过期的数据库余额放大并发超扣）；
// Redis 异常或水合失败时降级为数据库条件更新，保证服务可用。
func TryReserveUserQuota(id int, quota int) (bool, error) {
	_, reserved, err := TryReserveUserQuotaWithBuckets(id, quota)
	return reserved, err
}

// TryReserveUserQuotaWithBuckets is TryReserveUserQuota that also reports
// which buckets funded the reservation (free quota first), so a settlement
// or refund can restore the exact same buckets.
func TryReserveUserQuotaWithBuckets(id int, quota int) ([]UserQuotaBucket, bool, error) {
	return TryReserveUserQuotaWithBucketsKind(id, quota, "")
}

// TryReserveUserQuotaWithBucketsKind reserves wallet quota restricted to one
// bucket. kind is "" (free quota first, then paid), UserQuotaPaid or
// UserQuotaFree (only that bucket may fund the reservation).
func TryReserveUserQuotaWithBucketsKind(id int, quota int, kind string) ([]UserQuotaBucket, bool, error) {
	if quota < 0 {
		return nil, false, errors.New("quota 不能为负数！")
	}
	kind, ok := normalizeUserQuotaKind(kind)
	if !ok {
		return nil, false, errors.New("invalid user quota kind")
	}
	if quota == 0 {
		return nil, true, nil
	}
	if !common.RedisEnabled {
		return reserveUserQuotaDB(id, quota, kind)
	}

	result, paidSpent, err := cacheTryReserveUserQuota(id, int64(quota), kind)
	if err == nil && result == cacheQuotaMiss {
		if _, hydrateErr := GetUserCache(id); hydrateErr == nil {
			result, paidSpent, err = cacheTryReserveUserQuota(id, int64(quota), kind)
		}
	}
	if err != nil || result == cacheQuotaMiss {
		if err != nil {
			common.SysLog("user quota cache reserve unavailable, falling back to database: " + err.Error())
		}
		return reserveUserQuotaDB(id, quota, kind)
	}
	if result == cacheQuotaInsufficient {
		return nil, false, nil
	}
	buckets := make([]UserQuotaBucket, 0, 2)
	if freeSpent := quota - paidSpent; freeSpent > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaFree, Amount: freeSpent})
	}
	if paidSpent > 0 {
		buckets = append(buckets, UserQuotaBucket{Kind: UserQuotaPaid, Amount: paidSpent})
	}
	if err = persistUserQuotaBucketDelta(id, buckets); err != nil {
		if compensateErr := compensateQuotaCacheBuckets(id, buckets); compensateErr != nil {
			common.SysError(fmt.Sprintf("failed to compensate reserved user quota: %s", compensateErr.Error()))
		}
		return nil, false, err
	}
	return buckets, true, nil
}

// compensateQuotaCacheBuckets reverses a cache reservation whose database
// write failed, restoring exactly the buckets the cache script deducted.
func compensateQuotaCacheBuckets(id int, buckets []UserQuotaBucket) error {
	if len(buckets) == 0 {
		return nil
	}
	if err := cacheApplyUserQuotaBuckets(id, buckets, 1); err != nil {
		return fmt.Errorf("result=%d error=%v", 0, err)
	}
	return nil
}

// TryReserveTokenQuota atomically checks and deducts a token quota. Unlimited
// tokens skip the balance check but still update remain/used accounting.
func TryReserveTokenQuota(id int, key string, quota int, unlimited bool) (bool, error) {
	if quota < 0 {
		return false, errors.New("quota 不能为负数！")
	}
	if quota == 0 {
		return true, nil
	}
	if unlimited {
		return true, DecreaseTokenQuota(id, key, quota)
	}
	if !common.RedisEnabled {
		return reserveTokenQuotaDB(id, quota)
	}

	result, err := cacheTryReserveTokenQuota(id, key, int64(quota))
	if err == nil && result == cacheQuotaMiss {
		if _, hydrateErr := GetTokenByKey(key, true); hydrateErr == nil {
			result, err = cacheTryReserveTokenQuota(id, key, int64(quota))
		}
	}
	if err != nil || result == cacheQuotaMiss {
		if err != nil {
			common.SysLog("token quota cache reserve unavailable, falling back to database: " + err.Error())
		}
		return reserveTokenQuotaDB(id, quota)
	}
	if result == cacheQuotaInsufficient {
		return false, nil
	}
	if err = persistTokenQuotaDelta(id, -quota); err != nil {
		compensated, compensateErr := cacheApplyTokenQuotaDelta(id, key, int64(quota))
		if compensateErr != nil || compensated != cacheQuotaOK {
			common.SysError(fmt.Sprintf("failed to compensate reserved token quota: result=%d error=%v", compensated, compensateErr))
		}
		return false, err
	}
	return true, nil
}
