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
import { render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'

import { formatQuota } from '@/lib/format'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { WalletStatsCard } from '../wallet-stats-card'

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'USD' },
  })
})

describe('WalletStatsCard', () => {
  it('shows paid and free quota as separate large blocks above the summary', () => {
    render(
      <WalletStatsCard
        user={{
          id: 1,
          username: 'alice',
          quota: 1500,
          paid_quota: 1000,
          free_quota: 500,
          used_quota: 200,
          request_count: 3,
          aff_quota: 0,
          aff_history_quota: 0,
          aff_count: 0,
          group: 'default',
        }}
      />
    )

    const paid = screen.getByText('Paid quota').closest('div.rounded-xl')
    const free = screen.getByText('Free quota').closest('div.rounded-xl')
    expect(paid).not.toBeNull()
    expect(free).not.toBeNull()
    expect(paid).not.toBe(free)
    expect(within(paid as HTMLElement).getByText(formatQuota(1000))).toBeVisible()
    expect(within(free as HTMLElement).getByText(formatQuota(500))).toBeVisible()
    expect(
      within(paid as HTMLElement).getByText(
        'Added by top-up and paid subscription grants'
      )
    ).toBeVisible()
    expect(
      within(free as HTMLElement).getByText(
        'Granted by check-in and admin rewards'
      )
    ).toBeVisible()

    // The combined balance remains available in the summary row.
    expect(screen.getByText('Current Balance')).toBeVisible()
  })

  it('treats missing bucket fields as zero', () => {
    render(
      <WalletStatsCard
        user={{ id: 2, username: 'bob', quota: 700 } as never}
      />
    )
    expect(
      screen.getAllByText(formatQuota(0), {
        selector: '.font-mono.text-2xl',
      })
    ).toHaveLength(2)
  })
})
