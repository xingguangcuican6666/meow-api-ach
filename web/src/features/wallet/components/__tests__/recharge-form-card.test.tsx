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
import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, test, vi } from 'vitest'

import type { TopupInfo, WaffoPancakeCurrency } from '../../types'
import { RechargeFormCard } from '../recharge-form-card'

const topupInfo = {
  enable_online_topup: false,
  enable_stripe_topup: false,
  pay_methods: [],
  min_topup: 1,
  stripe_min_topup: 1,
  amount_options: [],
  discount: {},
  enable_redemption: false,
  waffo_pancake_minima: {
    USD: '1',
    CNY: '1',
    JPY: '100',
    HKD: '8',
    EUR: '1',
    GBP: '1',
  },
} satisfies TopupInfo

function renderPancakeCard(props: {
  amount?: string
  currency?: WaffoPancakeCurrency
  bonus?: number
  quota?: number | null
  onAmountChange?: (amount: string) => void
  onCurrencyChange?: (currency: WaffoPancakeCurrency) => void
  onPay?: () => void
}) {
  const onAmountChange = props.onAmountChange ?? vi.fn()
  const onCurrencyChange = props.onCurrencyChange ?? vi.fn()
  const onPay = props.onPay ?? vi.fn()

  render(
    <RechargeFormCard
      topupInfo={topupInfo}
      presetAmounts={[]}
      selectedPreset={null}
      onSelectPreset={vi.fn()}
      topupAmount={1}
      onTopupAmountChange={vi.fn()}
      paymentAmount={0}
      calculating={false}
      onPaymentMethodSelect={vi.fn()}
      paymentLoading={null}
      redemptionCode=''
      onRedemptionCodeChange={vi.fn()}
      onRedeem={vi.fn()}
      redeeming={false}
      enableWaffoPancakeTopup
      waffoPancakeAmount={props.amount ?? '1'}
      waffoPancakeCurrency={props.currency ?? 'USD'}
      waffoPancakeBonusQuota={props.bonus}
      waffoPancakeQuota={props.quota ?? 0}
      onWaffoPancakeAmountChange={onAmountChange}
      onWaffoPancakeCurrencyChange={onCurrencyChange}
      onWaffoPancakePay={onPay}
    />
  )

  return { onAmountChange, onCurrencyChange, onPay }
}

describe('RechargeFormCard Waffo Pancake payment', () => {
  test('separates the bonus from the base credit', () => {
    renderPancakeCard({ quota: 4995000, bonus: 1665000 })
    expect(screen.getByText(/3.33 .*Bonus/).parentElement).toHaveTextContent(
      '6.66 + 3.33 (Bonus)'
    )
  })

  test('shows the Pancake form when it is the only configured top-up method', () => {
    renderPancakeCard({ quota: 500000 })

    expect(screen.getByLabelText('Waffo Pancake payment amount')).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Continue to payment' })
    ).toBeEnabled()
  })

  test('disables checkout until the amount meets the selected currency constraints and quote exists', () => {
    renderPancakeCard({ amount: '7', currency: 'HKD', quota: null })

    const amount = screen.getByLabelText('Waffo Pancake payment amount')
    expect(amount).toHaveAttribute('min', '8')
    expect(screen.getByText('Minimum payment: 8 HKD')).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Continue to payment' })
    ).toBeDisabled()
  })

  test('passes edited amount and selected currency back to wallet state', async () => {
    const onAmountChange = vi.fn()
    const onCurrencyChange = vi.fn()
    const { onPay } = renderPancakeCard({
      amount: '100',
      currency: 'JPY',
      quota: 100000,
      onAmountChange,
      onCurrencyChange,
    })

    fireEvent.change(screen.getByLabelText('Waffo Pancake payment amount'), {
      target: { value: '250' },
    })
    expect(onAmountChange).toHaveBeenCalledWith('250')

    const user = userEvent.setup()
    await user.click(screen.getByRole('combobox', { name: 'Payment currency' }))
    await user.click(screen.getByRole('option', { name: 'HKD' }))
    expect(onCurrencyChange).toHaveBeenCalledWith('HKD')

    fireEvent.click(screen.getByRole('button', { name: 'Continue to payment' }))
    expect(onPay).toHaveBeenCalledOnce()
  })
})
