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
import { describe, expect, test } from 'vitest'

import { PAYMENT_TYPES } from '../constants'
import {
  dispatchSelectedPayment,
  getWaffoPancakeMinimum,
  isValidWaffoPancakeAmount,
  isStripePayment,
  isWaffoPayment,
  isWaffoPancakePayment,
} from './payment'

describe('Waffo Pancake currency constraints', () => {
  test.each([
    ['USD', '1'],
    ['CNY', '1'],
    ['JPY', '100'],
    ['HKD', '8'],
    ['EUR', '1'],
    ['GBP', '1'],
  ] as const)(
    'uses the %s minimum when no server override exists',
    (currency, minimum) => {
      expect(getWaffoPancakeMinimum(currency)).toBe(minimum)
    }
  )

  test('uses the server minimum override for display and validation', () => {
    expect(getWaffoPancakeMinimum('HKD', { HKD: '9' })).toBe('9')
    expect(isValidWaffoPancakeAmount('8', 'HKD', '9')).toBe(false)
    expect(isValidWaffoPancakeAmount('9', 'HKD', '9')).toBe(true)
  })

  test('rejects non-integer JPY and more than two decimals for other currencies', () => {
    expect(isValidWaffoPancakeAmount('100.5', 'JPY', '100')).toBe(false)
    expect(isValidWaffoPancakeAmount('1.001', 'USD', '1')).toBe(false)
    expect(isValidWaffoPancakeAmount('1.01', 'USD', '1')).toBe(true)
  })
})

describe('payment type classification', () => {
  test('keeps Waffo and Waffo Pancake on their dedicated flows', () => {
    expect(isWaffoPayment(PAYMENT_TYPES.WAFFO)).toBe(true)
    expect(isWaffoPayment(PAYMENT_TYPES.WAFFO_PANCAKE)).toBe(false)
    expect(isWaffoPancakePayment(PAYMENT_TYPES.WAFFO_PANCAKE)).toBe(true)
    expect(isWaffoPancakePayment(PAYMENT_TYPES.WAFFO)).toBe(false)
    expect(isStripePayment(PAYMENT_TYPES.STRIPE)).toBe(true)
  })
})

describe('payment dispatch', () => {
  test('keeps the selected Waffo method index through confirmation', async () => {
    const calls: string[] = []
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Card', type: PAYMENT_TYPES.WAFFO },
      120,
      3,
      {
        regular: async () => {
          calls.push('regular')
          return false
        },
        waffo: async (amount, index) => {
          calls.push(`waffo:${amount}:${index}`)
          return true
        },
        waffoPancake: async () => {
          calls.push('pancake')
          return false
        },
      }
    )

    expect(success).toBe(true)
    expect(calls).toEqual(['waffo:120:3'])
  })

  test('submits the selected Pancake amount and currency', async () => {
    const calls: string[] = []
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Pancake', type: PAYMENT_TYPES.WAFFO_PANCAKE },
      0,
      null,
      {
        regular: async () => false,
        waffo: async () => false,
        waffoPancake: async (amount, currency) => {
          calls.push(`${amount}:${currency}`)
          return true
        },
      },
      { amount: '100', currency: 'JPY' }
    )

    expect(success).toBe(true)
    expect(calls).toEqual(['100:JPY'])
  })

  test('does not submit Pancake checkout without a currency quote selection', async () => {
    let called = false
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Pancake', type: PAYMENT_TYPES.WAFFO_PANCAKE },
      0,
      null,
      {
        regular: async () => false,
        waffo: async () => false,
        waffoPancake: async () => {
          called = true
          return true
        },
      }
    )

    expect(success).toBe(false)
    expect(called).toBe(false)
  })

  test('does not create a Waffo order without a selected method index', async () => {
    let called = false
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Card', type: PAYMENT_TYPES.WAFFO },
      120,
      null,
      {
        regular: async () => false,
        waffo: async () => {
          called = true
          return true
        },
        waffoPancake: async () => false,
      }
    )

    expect(success).toBe(false)
    expect(called).toBe(false)
  })
})
