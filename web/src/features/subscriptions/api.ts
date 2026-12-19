/*
Copyright (C) 2023-2026 QuantumNous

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

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'

import type {
  ApiResponse,
  BatchGrantSubscriptionsRequest,
  BatchResetSubscriptionsRequest,
  GrantSubscriptionResetCardsRequest,
  ListSubscriptionResetCardsParams,
  ListSubscriptionsParams,
  ListSubscriptionsResponse,
  PlanRecord,
  PlanPayload,
  RedeemSubscriptionResetCardRequest,
  SubscriptionBatchResult,
  SubscriptionResetCard,
  SubscriptionResetCardGrantResult,
  SubscriptionResetCardListItem,
  SubscriptionResetCardUseResult,
  UserSubscriptionRecord,
  CreateUserSubscriptionRequest,
  ResetUserSubscriptionsRequest,
  ResetPlanSubscriptionsRequest,
  SubscriptionResetResult,
  SubscriptionPayResponse,
  SubscriptionPayRequest,
  SelfSubscriptionData,
} from './types'

// ============================================================================
// Admin Plan Management
// ============================================================================

export async function getAdminPlans(): Promise<ApiResponse<PlanRecord[]>> {
  const res = await api.get('/api/subscription/admin/plans')
  return res.data
}

export async function createPlan(
  data: PlanPayload
): Promise<ApiResponse<PlanRecord>> {
  const res = await api.post('/api/subscription/admin/plans', data)
  return res.data
}

export async function updatePlan(
  id: number,
  data: PlanPayload
): Promise<ApiResponse<PlanRecord>> {
  const res = await api.put(`/api/subscription/admin/plans/${id}`, data)
  return res.data
}

export async function patchPlanStatus(
  id: number,
  enabled: boolean
): Promise<ApiResponse> {
  const res = await api.patch(`/api/subscription/admin/plans/${id}`, {
    enabled,
  })
  return res.data
}

// ============================================================================
// Admin User Subscription Management
// ============================================================================

export async function getUserSubscriptions(
  userId: number
): Promise<ApiResponse<UserSubscriptionRecord[]>> {
  const res = await api.get(
    `/api/subscription/admin/users/${userId}/subscriptions`
  )
  return res.data
}

export async function createUserSubscription(
  userId: number,
  data: CreateUserSubscriptionRequest
): Promise<ApiResponse<{ message?: string }>> {
  const res = await api.post(
    `/api/subscription/admin/users/${userId}/subscriptions`,
    data
  )
  return res.data
}

export async function updateUserSubscriptionType(
  subId: number,
  type: 'paid' | 'free'
): Promise<ApiResponse> {
  const res = await api.put(
    `/api/subscription/admin/user_subscriptions/${subId}/type`,
    { type }
  )
  return res.data
}

export async function invalidateUserSubscription(
  subId: number
): Promise<ApiResponse<{ message?: string }>> {
  const res = await api.post(
    `/api/subscription/admin/user_subscriptions/${subId}/invalidate`
  )
  return res.data
}

export async function deleteUserSubscription(
  subId: number
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/subscription/admin/user_subscriptions/${subId}`
  )
  return res.data
}

export async function resetUserSubscriptionsByPlan(
  userId: number,
  data: ResetUserSubscriptionsRequest
): Promise<ApiResponse<SubscriptionResetResult>> {
  const res = await api.post(
    `/api/subscription/admin/users/${userId}/subscriptions/reset`,
    data
  )
  return res.data
}

export async function resetPlanSubscriptions(
  planId: number,
  data: ResetPlanSubscriptionsRequest
): Promise<ApiResponse<SubscriptionResetResult>> {
  const res = await api.post(
    `/api/subscription/admin/plans/${planId}/subscriptions/reset`,
    data
  )
  return res.data
}

// ============================================================================
// Cross-user Subscription Management (admin bulk operations)
// ============================================================================

/**
 * List subscriptions across every user, paginated and filterable. This is what
 * the bulk management view renders; it returns owner/plan names inline.
 */
export async function listAllSubscriptions(
  params: ListSubscriptionsParams = {}
): Promise<ListSubscriptionsResponse> {
  const res = await api.get('/api/subscription/admin/subscriptions', { params })
  return res.data
}

/** Grant one plan to many users at once. */
export async function batchGrantSubscriptions(
  data: BatchGrantSubscriptionsRequest
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post(
    '/api/subscription/admin/subscriptions/grant',
    data
  )
  return res.data
}

/** Cancel many subscriptions by id. */
export async function batchInvalidateSubscriptions(
  ids: number[]
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post(
    '/api/subscription/admin/subscriptions/invalidate',
    { ids }
  )
  return res.data
}

/** Reset usage counters on many subscriptions by id. */
export async function batchResetSubscriptions(
  data: BatchResetSubscriptionsRequest
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post(
    '/api/subscription/admin/subscriptions/reset',
    data
  )
  return res.data
}

/** Hard-delete many subscriptions by id. */
export async function batchDeleteSubscriptions(
  ids: number[]
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post('/api/subscription/admin/subscriptions/delete', {
    ids,
  })
  return res.data
}

// ============================================================================
// Subscription Reset Cards
// ============================================================================

/** List reset cards across users (root only). */
export async function listSubscriptionResetCards(
  params: ListSubscriptionResetCardsParams = {}
): Promise<
  ApiResponse<{
    page: number
    page_size: number
    total: number
    items: SubscriptionResetCardListItem[]
  }>
> {
  const res = await api.get('/api/subscription/reset_cards/admin', { params })
  return res.data
}

/** Mint `count` cards per user, all carrying the same configuration (root only). */
export async function grantSubscriptionResetCards(
  data: GrantSubscriptionResetCardsRequest
): Promise<ApiResponse<SubscriptionResetCardGrantResult>> {
  const res = await api.post('/api/subscription/reset_cards/admin/grant', data)
  return res.data
}

/** Disable unused cards; a spent card keeps its redemption record. */
export async function batchInvalidateSubscriptionResetCards(
  ids: number[]
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post('/api/subscription/reset_cards/admin/invalidate', {
    ids,
  })
  return res.data
}

/** Delete cards permanently. */
export async function batchDeleteSubscriptionResetCards(
  ids: number[]
): Promise<ApiResponse<SubscriptionBatchResult>> {
  const res = await api.post('/api/subscription/reset_cards/admin/delete', {
    ids,
  })
  return res.data
}

/** The caller's own cards. */
export async function getSelfSubscriptionResetCards(): Promise<
  ApiResponse<SubscriptionResetCard[]>
> {
  const res = await api.get('/api/subscription/reset_cards')
  return res.data
}

/** Redeem one of the caller's own cards by id or by key. */
export async function redeemSubscriptionResetCard(
  data: RedeemSubscriptionResetCardRequest
): Promise<ApiResponse<SubscriptionResetCardUseResult>> {
  const res = await api.post('/api/subscription/reset_cards/redeem', data)
  return res.data
}

// ============================================================================
// User-facing Subscription Payment
// ============================================================================

export async function paySubscriptionStripe(
  data: SubscriptionPayRequest
): Promise<SubscriptionPayResponse> {
  const res = await api.post('/api/subscription/stripe/pay', data)
  return res.data
}

export async function paySubscriptionCreem(
  data: SubscriptionPayRequest
): Promise<SubscriptionPayResponse> {
  const res = await api.post('/api/subscription/creem/pay', data)
  return res.data
}

export async function paySubscriptionWaffoPancake(
  data: SubscriptionPayRequest
): Promise<SubscriptionPayResponse> {
  const res = await api.post('/api/subscription/waffo-pancake/pay', data)
  return res.data
}

export async function paySubscriptionBalance(
  data: SubscriptionPayRequest
): Promise<SubscriptionPayResponse> {
  const res = await api.post('/api/subscription/balance/pay', data)
  return res.data
}

// Mints a Pancake OnetimeProduct (see controller for the OnetimeProduct vs
// SubscriptionProduct rationale) using persisted creds + StoreID.
export async function createWaffoPancakeSubscriptionProduct(data: {
  name: string
  amount: string
}): Promise<
  ApiResponse<{ product_id: string; product_name: string; store_id: string }>
> {
  const res = await api.post(
    '/api/option/waffo-pancake/subscription-product',
    data
  )
  return res.data
}

// Returns the OnetimeProducts in the saved Pancake store; empty when the
// gateway isn't fully configured.
export async function listWaffoPancakeSubscriptionProductOptions(): Promise<
  ApiResponse<{
    store_id: string
    products: { id: string; name: string; status: string }[]
  }>
> {
  const res = await api.get(
    '/api/option/waffo-pancake/subscription-product-options'
  )
  return res.data
}

export async function paySubscriptionEpay(
  data: SubscriptionPayRequest & { payment_method: string }
): Promise<SubscriptionPayResponse & { url?: string }> {
  const res = await api.post('/api/subscription/epay/pay', data)
  return {
    ...res.data,
    url: res.data.url || (res as unknown as { url?: string }).url,
  }
}

// ============================================================================
// User Self Subscriptions
// ============================================================================

export async function getSelfSubscriptions(): Promise<
  ApiResponse<UserSubscriptionRecord[]>
> {
  const res = await api.get('/api/subscription/self')
  return res.data
}

export async function getSelfSubscriptionFull(): Promise<
  ApiResponse<SelfSubscriptionData>
> {
  const res = await api.get('/api/subscription/self')
  return res.data
}

export async function getPublicPlans(): Promise<ApiResponse<PlanRecord[]>> {
  const res = await api.get('/api/subscription/plans')
  return res.data
}

export async function updateBillingPreference(
  preference: string
): Promise<ApiResponse<{ billing_preference?: string }>> {
  const res = await api.put('/api/subscription/self/preference', {
    billing_preference: preference,
  })
  return res.data
}

export async function getGroups(): Promise<ApiResponse<string[]>> {
  const res = await api.get('/api/group')
  return res.data
}
