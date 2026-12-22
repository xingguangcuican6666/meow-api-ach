package service

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/types"
)

// ---------------------------------------------------------------------------
// FundingSource — 资金来源接口（钱包 or 订阅）
// ---------------------------------------------------------------------------

// FundingSource 抽象了预扣费的资金来源。
type FundingSource interface {
	// Source 返回资金来源标识："wallet" 或 "subscription"
	Source() string
	// PreConsume 从该资金来源预扣 amount 额度
	PreConsume(amount int) error
	// Settle 根据差额调整资金来源（正数补扣，负数退还）
	Settle(delta int) error
	// Refund 退还所有预扣费
	Refund() error
}

// ---------------------------------------------------------------------------
// WalletFunding — 钱包资金来源实现
// ---------------------------------------------------------------------------

// ErrInsufficientWalletQuota 钱包原子预扣失败（余额不足），未发生任何扣减。
// BillingSession 据此映射为 ErrorCodeInsufficientUserQuota，
// 使 wallet_first 等计费偏好可以回退到订阅。
var ErrInsufficientWalletQuota = errors.New("wallet quota insufficient")

type WalletFunding struct {
	userId   int
	consumed int // 实际预扣的用户额度
	// kind restricts wallet spending to one bucket ("paid" / "free") for groups
	// configured with a quota type; empty keeps the free-first split.
	kind string
	// consumedBuckets records which wallet buckets funded the reservation
	// (free quota first), so a refund restores exactly the same buckets.
	consumedBuckets []model.UserQuotaBucket
}

func (w *WalletFunding) Source() string { return BillingSourceWallet }

// ReservedBuckets returns the wallet buckets still funding this request, so an
// asynchronous task can persist the split and refund the same buckets later.
func (w *WalletFunding) ReservedBuckets() []model.UserQuotaBucket {
	return append([]model.UserQuotaBucket(nil), w.consumedBuckets...)
}

func (w *WalletFunding) PreConsume(amount int) error {
	if amount <= 0 {
		return nil
	}
	buckets, reserved, err := model.TryReserveUserQuotaWithBucketsKind(w.userId, amount, w.kind)
	if err != nil {
		return err
	}
	if !reserved {
		return ErrInsufficientWalletQuota
	}
	w.consumed = amount
	w.consumedBuckets = buckets
	return nil
}

// Debit debit quota without an availability check and record the buckets it
// charged. A debit may leave the wallet in debt, mirroring DecreaseUserQuota.
func (w *WalletFunding) Debit(quota int) error {
	buckets, err := model.DebitUserQuotaWithKind(w.userId, quota, w.kind)
	if err != nil {
		return err
	}
	w.consumed += quota
	w.consumedBuckets = append(w.consumedBuckets, buckets...)
	return nil
}

// Credit refund quota into the given buckets and drop them from the recorded
// split. With no recorded split it credits free quota, the same default as
// IncreaseUserQuota.
func (w *WalletFunding) Credit(quota int, buckets []model.UserQuotaBucket) error {
	if quota <= 0 {
		return nil
	}
	if len(buckets) == 0 {
		if err := model.IncreaseUserQuota(w.userId, quota, false); err != nil {
			return err
		}
		w.consumed -= quota
		return nil
	}
	if total := userQuotaBucketsTotal(buckets); total != quota {
		quota = total
	}
	if err := model.CreditUserQuotaBuckets(w.userId, buckets, quota); err != nil {
		return err
	}
	w.consumed -= quota
	w.consumedBuckets = removeUserQuotaBuckets(w.consumedBuckets, buckets)
	return nil
}

func (w *WalletFunding) Settle(delta int) error {
	if delta == 0 {
		return nil
	}
	if delta > 0 {
		return w.Debit(delta)
	}
	refund := -delta
	if len(w.consumedBuckets) == 0 {
		return w.Credit(refund, nil)
	}
	return w.Credit(refund, takeUserQuotaBuckets(w.consumedBuckets, refund))
}

func (w *WalletFunding) Refund() error {
	if w.consumed <= 0 {
		return nil
	}
	if len(w.consumedBuckets) == 0 {
		// CreditUserQuotaBuckets 是 quota += N 的非幂等操作，不能重试，否则会多退额度。
		// 订阅的 RefundSubscriptionPreConsume 有 requestId 幂等保护所以可以重试。
		return model.CreditUserQuotaBuckets(w.userId, []model.UserQuotaBucket{{Kind: model.UserQuotaFree, Amount: w.consumed}}, w.consumed)
	}
	return model.CreditUserQuotaBuckets(w.userId, w.consumedBuckets, w.consumed)
}

func userQuotaBucketsTotal(buckets []model.UserQuotaBucket) int {
	total := 0
	for _, bucket := range buckets {
		total += bucket.Amount
	}
	return total
}

// mergeUserQuotaBuckets sums two paid/free splits into one.
func mergeUserQuotaBuckets(a, b []model.UserQuotaBucket) []model.UserQuotaBucket {
	result := make([]model.UserQuotaBucket, 0, len(a)+len(b))
	result = append(result, a...)
	result = append(result, b...)
	return result
}

// takeUserQuotaBuckets selects up to amount from a recorded split. It takes
// paid quota first so the remaining consumed split matches a free-first
// split of the reduced cost.
func takeUserQuotaBuckets(recorded []model.UserQuotaBucket, amount int) []model.UserQuotaBucket {
	result := make([]model.UserQuotaBucket, 0, 2)
	remaining := amount
	for _, kind := range []string{model.UserQuotaPaid, model.UserQuotaFree} {
		for _, bucket := range recorded {
			if remaining <= 0 {
				break
			}
			if bucket.Kind != kind {
				continue
			}
			take := min(bucket.Amount, remaining)
			if take > 0 {
				result = append(result, model.UserQuotaBucket{Kind: kind, Amount: take})
				remaining -= take
			}
		}
	}
	return result
}

func removeUserQuotaBuckets(recorded []model.UserQuotaBucket, refunded []model.UserQuotaBucket) []model.UserQuotaBucket {
	if len(recorded) == 0 {
		return recorded
	}
	result := make([]model.UserQuotaBucket, 0, len(recorded))
	for _, bucket := range recorded {
		remaining := bucket.Amount
		for _, taken := range refunded {
			if taken.Kind == bucket.Kind {
				remaining -= taken.Amount
			}
		}
		if remaining > 0 {
			result = append(result, model.UserQuotaBucket{Kind: bucket.Kind, Amount: remaining})
		}
	}
	return result
}

// ---------------------------------------------------------------------------
// SubscriptionFunding — 订阅资金来源实现
// ---------------------------------------------------------------------------

type SubscriptionFunding struct {
	requestId      string
	userId         int
	modelName      string
	amount         int64 // 预扣的订阅额度（subConsume）
	subscriptionId int
	preConsumed    int64
	limitRefs      []types.SubscriptionLimitRef
	// 以下字段在 PreConsume 成功后填充，供 RelayInfo 同步使用
	AmountTotal           int64
	AmountUsedAfter       int64
	PlanId                int
	PlanTitle             string
	PlanType              string
	allowFreeSubscription bool
}

func (s *SubscriptionFunding) Source() string { return BillingSourceSubscription }

func (s *SubscriptionFunding) PreConsume(_ int) error {
	// amount 参数被忽略，使用内部 s.amount（已在构造时根据 preConsumedQuota 计算）
	res, err := model.PreConsumeUserSubscription(s.requestId, s.userId, s.modelName, 0, s.amount, s.allowFreeSubscription)
	if err != nil {
		return err
	}
	s.subscriptionId = res.UserSubscriptionId
	s.preConsumed = res.PreConsumed
	s.limitRefs = res.LimitRefs
	s.AmountTotal = res.AmountTotal
	s.AmountUsedAfter = res.AmountUsedAfter
	// 获取订阅计划信息
	if planInfo, err := model.GetSubscriptionPlanInfoByUserSubscriptionId(res.UserSubscriptionId); err == nil && planInfo != nil {
		s.PlanId = planInfo.PlanId
		s.PlanTitle = planInfo.PlanTitle
		s.PlanType = planInfo.PlanType
	}
	return nil
}

func (s *SubscriptionFunding) Settle(delta int) error {
	if delta == 0 {
		return nil
	}
	return model.PostConsumeUserSubscriptionDeltaWithLimits(s.subscriptionId, int64(delta), s.limitRefs)
}

func (s *SubscriptionFunding) Refund() error {
	if s.preConsumed <= 0 {
		return nil
	}
	return refundWithRetry(func() error {
		return model.RefundSubscriptionPreConsume(s.requestId)
	})
}

// refundWithRetry 尝试多次执行退款操作以提高成功率，只能用于基于事务的退款函数！！！！！！
// try to refund with retries, only for refund functions based on transactions!!!
func refundWithRetry(fn func() error) error {
	if fn == nil {
		return nil
	}
	const maxAttempts = 3
	var lastErr error
	for i := range maxAttempts {
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i < maxAttempts-1 {
			time.Sleep(time.Duration(200*(i+1)) * time.Millisecond)
		}
	}
	return lastErr
}
