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
import i18next from 'i18next'
import { useState, useCallback } from 'react'
import { toast } from 'sonner'

import { handleServerError } from '@/lib/handle-server-error'

import {
  calculateAmount,
  calculateStripeAmount,
  calculateWaffoAmount,
  calculateWaffoPancakeAmount,
  requestPayment,
  requestStripePayment,
  isApiSuccess,
} from '../api'
import {
  isStripePayment,
  isWaffoPayment,
  isWaffoPancakePayment,
  submitPaymentForm,
} from '../lib'
import type { AmountRequest, AmountResponse } from '../types'

// ============================================================================
// Payment Hook
// ============================================================================

type AmountCalculator = (request: AmountRequest) => Promise<AmountResponse>

/** Result of asking the backend how much a payment method will charge. */
export interface PaymentAmountResult {
  amount: number
  /** Settlement currency of the gateway (ISO 4217); undefined for local display amounts. */
  currency?: string
  /**
   * Whether `amount` is the final amount charged by an external gateway.
   * Regular (epay) calculators return amounts in the site's display currency.
   */
  settled: boolean
}

/** ISO 4217 codes commonly settled by the supported gateways. */
const KNOWN_GATEWAY_CURRENCIES = new Set([
  'USD',
  'EUR',
  'CNY',
  'JPY',
  'GBP',
  'HKD',
  'SGD',
  'AUD',
  'CAD',
  'KRW',
  'IDR',
  'VND',
  'THB',
  'MYR',
  'PHP',
  'INR',
  'BRL',
  'MXN',
  'TWD',
  'AED',
])

export interface PaymentAmountCalculators {
  regular: AmountCalculator
  stripe: AmountCalculator
  waffo: AmountCalculator
  waffoPancake: AmountCalculator
}

const defaultPaymentAmountCalculators: PaymentAmountCalculators = {
  regular: calculateAmount,
  stripe: calculateStripeAmount,
  waffo: calculateWaffoAmount,
  waffoPancake: calculateWaffoPancakeAmount,
}

export async function requestPaymentAmount(
  topupAmount: number,
  paymentType: string,
  calculators: PaymentAmountCalculators = defaultPaymentAmountCalculators
): Promise<PaymentAmountResult> {
  let calculator = calculators.regular
  let settled = false
  if (isStripePayment(paymentType)) {
    calculator = calculators.stripe
    settled = true
  } else if (isWaffoPayment(paymentType)) {
    calculator = calculators.waffo
    settled = true
  } else if (isWaffoPancakePayment(paymentType)) {
    calculator = calculators.waffoPancake
    settled = true
  }

  const response = await calculator({ amount: topupAmount })
  if (!isApiSuccess(response) || !response.data) {
    return { amount: 0, settled }
  }

  const rawCurrency = response.currency
  const currency =
    typeof rawCurrency === 'string' &&
    KNOWN_GATEWAY_CURRENCIES.has(rawCurrency.trim().toUpperCase())
      ? rawCurrency.trim().toUpperCase()
      : undefined

  return {
    amount: Number.parseFloat(response.data),
    currency: settled ? currency : undefined,
    settled,
  }
}

export function usePayment() {
  const [amount, setAmount] = useState<number>(0)
  const [currency, setCurrency] = useState<string | undefined>(undefined)
  const [calculating, setCalculating] = useState(false)
  const [processing, setProcessing] = useState(false)

  // Calculate payment amount
  const calculatePaymentAmount = useCallback(
    async (topupAmount: number, paymentType: string) => {
      try {
        setCalculating(true)
        const result = await requestPaymentAmount(topupAmount, paymentType)
        setAmount(result.amount)
        setCurrency(result.currency)
        return result.amount
      } catch {
        setAmount(0)
        setCurrency(undefined)
        return 0
      } finally {
        setCalculating(false)
      }
    },
    []
  )

  // Process payment
  const processPayment = useCallback(
    async (topupAmount: number, paymentType: string) => {
      try {
        setProcessing(true)

        const isStripe = isStripePayment(paymentType)
        const amount = Math.floor(topupAmount)

        const response = isStripe
          ? await requestStripePayment({
              amount,
              payment_method: 'stripe',
            })
          : await requestPayment({
              amount,
              payment_method: paymentType,
            })

        if (!isApiSuccess(response)) {
          handleServerError(response, i18next.t('Payment request failed'))
          return false
        }

        // Handle Stripe payment
        if (isStripe && response.data?.pay_link) {
          window.open(response.data.pay_link as string, '_blank')
          toast.success(i18next.t('Redirecting to payment page...'))
          return true
        }

        // Handle non-Stripe payment
        if (!isStripe && response.data) {
          const url = (response as unknown as { url?: string }).url
          if (url) {
            submitPaymentForm(url, response.data)
            toast.success(i18next.t('Redirecting to payment page...'))
            return true
          }
        }

        return false
      } catch (error) {
        handleServerError(error, i18next.t('Payment request failed'))
        return false
      } finally {
        setProcessing(false)
      }
    },
    []
  )

  return {
    amount,
    currency,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
    setAmount,
  }
}
