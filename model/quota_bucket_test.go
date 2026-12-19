package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createBucketTestUser(t *testing.T, paid, free int) User {
	t.Helper()
	user := User{
		Username:  "bucket-user-" + randStringForBucketTest(),
		Status:    1,
		PaidQuota: paid,
		FreeQuota: free,
		Quota:     paid + free,
		AffCode:   "bucket-aff-" + randStringForBucketTest(),
	}
	require.NoError(t, DB.Create(&user).Error)
	return user
}

func randStringForBucketTest() string {
	return common.GetRandomString(10)
}

func getBucketTestUser(t *testing.T, id int) User {
	t.Helper()
	var user User
	require.NoError(t, DB.Select("quota", "paid_quota", "free_quota").First(&user, id).Error)
	return user
}

func assertBuckets(t *testing.T, id int, paid, free int) {
	t.Helper()
	user := getBucketTestUser(t, id)
	assert.Equal(t, paid, user.PaidQuota, "paid quota")
	assert.Equal(t, free, user.FreeQuota, "free quota")
	assert.Equal(t, paid+free, user.Quota, "total quota")
}

func TestSplitUserQuotaDebitSpendsFreeFirst(t *testing.T) {
	assert.Nil(t, SplitUserQuotaDebit(0, 100))
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaFree, Amount: 40}}, SplitUserQuotaDebit(40, 100))
	assert.Equal(t, []UserQuotaBucket{
		{Kind: UserQuotaFree, Amount: 30},
		{Kind: UserQuotaPaid, Amount: 20},
	}, SplitUserQuotaDebit(50, 30))
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaPaid, Amount: 10}}, SplitUserQuotaDebit(10, -5))
}

func TestFormatAndParseUserQuotaBuckets(t *testing.T) {
	assert.Equal(t, "", FormatUserQuotaBuckets(nil))
	assert.Equal(t, "paid=100,free=20", FormatUserQuotaBuckets([]UserQuotaBucket{
		{Kind: UserQuotaFree, Amount: 20},
		{Kind: UserQuotaPaid, Amount: 100},
	}))
	assert.Nil(t, ParseUserQuotaBuckets(""))
	assert.Nil(t, ParseUserQuotaBuckets("garbage"))
	assert.Nil(t, ParseUserQuotaBuckets("paid=-1"))
	assert.Equal(t, []UserQuotaBucket{
		{Kind: UserQuotaPaid, Amount: 100},
		{Kind: UserQuotaFree, Amount: 20},
	}, ParseUserQuotaBuckets("paid=100,free=20"))
	// Round trip.
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaFree, Amount: 7}},
		ParseUserQuotaBuckets(FormatUserQuotaBuckets([]UserQuotaBucket{{Kind: UserQuotaFree, Amount: 7}})))
}

func TestDebitUserQuotaMovesBothColumns(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 30)

	buckets, err := DebitUserQuota(user.Id, 50)
	require.NoError(t, err)
	assert.Equal(t, []UserQuotaBucket{
		{Kind: UserQuotaFree, Amount: 30},
		{Kind: UserQuotaPaid, Amount: 20},
	}, buckets)
	assertBuckets(t, user.Id, 80, 0)

	// Refunding the recorded split restores the exact buckets.
	require.NoError(t, CreditUserQuotaBuckets(user.Id, buckets, 50))
	assertBuckets(t, user.Id, 100, 30)
}

func TestDebitUserQuotaWithKnownSplit(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 30)

	// A refund of an earlier paid charge spends paid even when free exists.
	buckets, err := DeductUserQuotaWithSplit(user.Id, 25, []UserQuotaBucket{{Kind: UserQuotaPaid, Amount: 25}})
	require.NoError(t, err)
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaPaid, Amount: 25}}, buckets)
	assertBuckets(t, user.Id, 75, 30)
}

func TestIncreaseUserQuotaCreditsFreeBucket(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 0)

	require.NoError(t, IncreaseUserQuota(user.Id, 40, true))
	assertBuckets(t, user.Id, 100, 40)

	// DecreaseUserQuota splits free-first.
	require.NoError(t, DecreaseUserQuota(user.Id, 15, true))
	assertBuckets(t, user.Id, 100, 25)
}

func TestTryReserveUserQuotaWithBucketsFreeFirst(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 60)

	buckets, reserved, err := TryReserveUserQuotaWithBuckets(user.Id, 80)
	require.NoError(t, err)
	require.True(t, reserved)
	assert.Equal(t, []UserQuotaBucket{
		{Kind: UserQuotaFree, Amount: 60},
		{Kind: UserQuotaPaid, Amount: 20},
	}, buckets)
	assertBuckets(t, user.Id, 80, 0)

	_, reserved, err = TryReserveUserQuotaWithBuckets(user.Id, 81)
	require.NoError(t, err)
	assert.False(t, reserved)
	assertBuckets(t, user.Id, 80, 0)
}

func TestMigrateWalletQuotaBucketsBackfillsFreeOnce(t *testing.T) {
	truncateTables(t)
	legacy := createBucketTestUser(t, 0, 0)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", legacy.Id).Update("quota", 500).Error)
	split := createBucketTestUser(t, 200, 50)
	negative := createBucketTestUser(t, 0, 0)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", negative.Id).Update("quota", -30).Error)

	require.NoError(t, migrateWalletQuotaBuckets())
	assertBuckets(t, legacy.Id, 0, 500)
	assertBuckets(t, split.Id, 200, 50)
	assertBuckets(t, negative.Id, 0, -30)

	// Second run is a no-op and does not touch a wallet that legitimately
	// reached total zero with both buckets zero.
	spent := createBucketTestUser(t, 0, 0)
	require.NoError(t, migrateWalletQuotaBuckets())
	assertBuckets(t, legacy.Id, 0, 500)
	assertBuckets(t, spent.Id, 0, 0)
}

func TestSubscriptionTypeForSource(t *testing.T) {
	assert.Equal(t, SubscriptionTypeFree, subscriptionTypeForSource("admin"))
	assert.Equal(t, SubscriptionTypePaid, subscriptionTypeForSource("balance"))
	assert.Equal(t, SubscriptionTypePaid, subscriptionTypeForSource("order"))
}

func TestCreateUserSubscriptionSetsType(t *testing.T) {
	truncateTables(t)
	plan := &SubscriptionPlan{Title: "bucket plan", PriceAmount: 1, DurationUnit: SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 1000, Enabled: true}
	require.NoError(t, DB.Create(plan).Error)
	user := createBucketTestUser(t, 0, 0)

	paidSub, err := CreateUserSubscriptionFromPlanTx(DB, user.Id, plan, "balance")
	require.NoError(t, err)
	assert.Equal(t, SubscriptionTypePaid, paidSub.Type)

	freeSub, err := CreateUserSubscriptionFromPlanTx(DB, user.Id, plan, "admin")
	require.NoError(t, err)
	assert.Equal(t, SubscriptionTypeFree, freeSub.Type)

	var fromDB UserSubscription
	require.NoError(t, DB.First(&fromDB, paidSub.Id).Error)
	assert.Equal(t, SubscriptionTypePaid, fromDB.Type)
}

func TestPurchaseSubscriptionWithBalanceSpendsPaidOnly(t *testing.T) {
	truncateTables(t)
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })

	plan := &SubscriptionPlan{Title: "paid plan", PriceAmount: 1, DurationUnit: SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 1000, Enabled: true}
	require.NoError(t, DB.Create(plan).Error)

	// Free quota alone cannot buy a paid subscription.
	freeOnly := createBucketTestUser(t, 0, 1_000_000)
	err := PurchaseSubscriptionWithBalance(freeOnly.Id, plan.Id)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "付费余额不足")
	assertBuckets(t, freeOnly.Id, 0, 1_000_000)

	// Paid quota covers the price and only the paid bucket moves.
	buyer := createBucketTestUser(t, 600_000, 1_000_000)
	require.NoError(t, PurchaseSubscriptionWithBalance(buyer.Id, plan.Id))
	assertBuckets(t, buyer.Id, 100_000, 1_000_000)

	var sub UserSubscription
	require.NoError(t, DB.Where("user_id = ?", buyer.Id).First(&sub).Error)
	assert.Equal(t, SubscriptionTypePaid, sub.Type)
}

func TestAdjustUserQuotaGrantsAndTakesFreeQuota(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 20)

	_, err := AdjustUserQuota(user.Id, 100, "add", 50)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 100, 70)

	// Subtract is taken free-first.
	_, err = AdjustUserQuota(user.Id, 100, "subtract", 90)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 80, 0)

	// Override moves the difference into the free bucket.
	_, err = AdjustUserQuota(user.Id, 100, "override", 200)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 80, 120)
}

func TestCreditTopUpQuotaFundsPaidBucket(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 10, 20)

	err := DB.Transaction(func(tx *gorm.DB) error {
		return creditTopUpQuota(tx, user.Id, 500, nil)
	})
	require.NoError(t, err)
	assertBuckets(t, user.Id, 510, 20)
}

func TestTryReserveUserQuotaWithBucketsKind(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 60)

	// A free-only group cannot spend paid quota.
	_, reserved, err := TryReserveUserQuotaWithBucketsKind(user.Id, 61, UserQuotaFree)
	require.NoError(t, err)
	assert.False(t, reserved)
	assertBuckets(t, user.Id, 100, 60)

	buckets, reserved, err := TryReserveUserQuotaWithBucketsKind(user.Id, 40, UserQuotaFree)
	require.NoError(t, err)
	require.True(t, reserved)
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaFree, Amount: 40}}, buckets)
	assertBuckets(t, user.Id, 100, 20)

	// A paid-only group ignores the free balance and needs paid quota alone.
	_, reserved, err = TryReserveUserQuotaWithBucketsKind(user.Id, 120, UserQuotaPaid)
	require.NoError(t, err)
	assert.False(t, reserved)

	buckets, reserved, err = TryReserveUserQuotaWithBucketsKind(user.Id, 30, UserQuotaPaid)
	require.NoError(t, err)
	require.True(t, reserved)
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaPaid, Amount: 30}}, buckets)
	assertBuckets(t, user.Id, 70, 20)

	_, _, err = TryReserveUserQuotaWithBucketsKind(user.Id, 10, "vip")
	require.Error(t, err)
}

func TestDebitUserQuotaWithKind(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 60)

	// Empty kind keeps free-first.
	buckets, err := DebitUserQuotaWithKind(user.Id, 50, "")
	require.NoError(t, err)
	assert.Len(t, buckets, 1)
	assert.Equal(t, UserQuotaFree, buckets[0].Kind)
	assert.Equal(t, 50, buckets[0].Amount)
	assertBuckets(t, user.Id, 100, 10)

	buckets, err = DebitUserQuotaWithKind(user.Id, 30, UserQuotaPaid)
	require.NoError(t, err)
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaPaid, Amount: 30}}, buckets)
	assertBuckets(t, user.Id, 70, 10)

	// A restricted debit may leave the bucket negative.
	buckets, err = DebitUserQuotaWithKind(user.Id, 25, UserQuotaFree)
	require.NoError(t, err)
	assert.Equal(t, []UserQuotaBucket{{Kind: UserQuotaFree, Amount: 25}}, buckets)
	assertBuckets(t, user.Id, 70, -15)

	_, err = DebitUserQuotaWithKind(user.Id, 10, "vip")
	require.Error(t, err)

	require.NoError(t, DB.Transaction(func(tx *gorm.DB) error {
		_, err := DebitUserQuotaTxWithKind(tx, user.Id, 20, UserQuotaPaid)
		return err
	}))
	assertBuckets(t, user.Id, 50, -15)
}

func TestAdjustUserQuotaByKind(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 100, 20)

	_, err := AdjustUserQuotaByKind(user.Id, 100, "add", 50, UserQuotaPaid)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 150, 20)

	_, err = AdjustUserQuotaByKind(user.Id, 100, "subtract", 40, UserQuotaPaid)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 110, 20)

	// Override with a bucket replaces that bucket and keeps the other one.
	_, err = AdjustUserQuotaByKind(user.Id, 100, "override", 80, UserQuotaFree)
	require.NoError(t, err)
	assertBuckets(t, user.Id, 110, 80)

	// Override without a bucket sets the total; the difference moves into the
	// free bucket on an increase and is taken free-first on a decrease.
	_, err = AdjustUserQuotaByKind(user.Id, 100, "override", 300, "")
	require.NoError(t, err)
	assertBuckets(t, user.Id, 110, 190)

	_, err = AdjustUserQuotaByKind(user.Id, 100, "add", 10, "vip")
	require.ErrorIs(t, err, ErrInvalidUserQuotaAdjustment)
}

func TestGetUserQuotaBuckets(t *testing.T) {
	truncateTables(t)
	user := createBucketTestUser(t, 70, 30)

	balance, err := GetUserQuotaBuckets(user.Id, true)
	require.NoError(t, err)
	assert.Equal(t, UserQuotaBalance{Quota: 100, Paid: 70, Free: 30}, balance)
	assert.Equal(t, 70, balance.Amount(UserQuotaPaid))
	assert.Equal(t, 30, balance.Amount(UserQuotaFree))
	assert.Equal(t, 100, balance.Amount(""))

	_, err = GetUserQuotaBuckets(user.Id+999999, true)
	require.Error(t, err)
}

func TestAdminSubscriptionTypeAdministration(t *testing.T) {
	truncateTables(t)
	plan := &SubscriptionPlan{Title: "type plan", PriceAmount: 1, DurationUnit: SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 1000, Enabled: true}
	require.NoError(t, DB.Create(plan).Error)
	user := createBucketTestUser(t, 0, 0)

	msg, err := AdminBindSubscriptionWithType(user.Id, plan.Id, "", "")
	require.NoError(t, err)
	assert.Empty(t, msg)
	var sub UserSubscription
	require.NoError(t, DB.Where("user_id = ?", user.Id).First(&sub).Error)
	assert.Equal(t, SubscriptionTypeFree, sub.Type)

	_, err = AdminBindSubscriptionWithType(user.Id, plan.Id, "", SubscriptionTypePaid)
	require.NoError(t, err)
	var sub2 UserSubscription
	require.NoError(t, DB.Where("user_id = ? AND plan_type = ?", user.Id, SubscriptionTypePaid).First(&sub2).Error)

	previous, err := AdminUpdateUserSubscriptionType(sub.Id, SubscriptionTypePaid)
	require.NoError(t, err)
	assert.Equal(t, SubscriptionTypeFree, previous)
	require.NoError(t, DB.First(&sub, sub.Id).Error)
	assert.Equal(t, SubscriptionTypePaid, sub.Type)

	_, err = AdminUpdateUserSubscriptionType(sub.Id, "vip")
	require.Error(t, err)

	result, err := BatchGrantSubscriptionToUsersWithType([]int{user.Id}, plan.Id, SubscriptionTypePaid)
	require.NoError(t, err)
	assert.Equal(t, 1, result.Succeeded)

	subs, total, err := ListUserSubscriptions(UserSubscriptionListFilter{Type: SubscriptionTypePaid}, &common.PageInfo{Page: 1, PageSize: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, subs, 3)
}
