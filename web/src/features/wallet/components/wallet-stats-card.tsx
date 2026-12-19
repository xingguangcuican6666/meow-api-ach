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
import { Activity, BarChart3, Coins, Gift, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { UserWalletData } from '../types'

interface WalletStatsCardProps {
  user: UserWalletData | null
  loading?: boolean
}

interface LargeQuotaBlockProps {
  label: string
  hint: string
  value: number
  icon: typeof Coins
  tone: IconBadgeTone
  accent: string
}

function LargeQuotaBlock(props: LargeQuotaBlockProps) {
  const Icon = props.icon
  return (
    <div className='bg-card relative min-w-0 overflow-hidden rounded-xl border p-4 sm:p-5'>
      <div
        className={cn(
          'pointer-events-none absolute inset-x-0 top-0 h-1',
          props.accent
        )}
      />
      <div className='flex items-center gap-2'>
        <IconBadge tone={props.tone} size='stat'>
          <Icon />
        </IconBadge>
        <div className='text-muted-foreground truncate text-xs font-medium tracking-wider uppercase'>
          {props.label}
        </div>
      </div>
      <div className='text-foreground mt-3 font-mono text-2xl font-bold tracking-tight break-all tabular-nums sm:text-3xl'>
        {formatQuota(props.value)}
      </div>
      <div className='text-muted-foreground/70 mt-1.5 text-xs'>
        {props.hint}
      </div>
    </div>
  )
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t } = useTranslation()
  if (props.loading) {
    return (
      <div className='space-y-3'>
        <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
          {['paid', 'free'].map((key) => (
            <div key={key} className='rounded-xl border p-4 sm:p-5'>
              <Skeleton className='h-3.5 w-24' />
              <Skeleton className='mt-3 h-8 w-40' />
              <Skeleton className='mt-2 h-3.5 w-28' />
            </div>
          ))}
        </div>
        <div className='grid grid-cols-3 divide-x rounded-lg border'>
          {['balance', 'usage', 'requests'].map((key) => (
            <div key={key} className='min-w-0 px-2.5 py-2.5 sm:px-5 sm:py-4'>
              <Skeleton className='h-3.5 w-full' />
              <Skeleton className='mt-2 h-6 w-full sm:h-7' />
              <Skeleton className='mt-1.5 hidden h-3.5 w-24 md:block' />
            </div>
          ))}
        </div>
      </div>
    )
  }

  const stats: {
    label: string
    value: string
    description: string
    icon: typeof Activity
    tone: IconBadgeTone
  }[] = [
    {
      label: t('Current Balance'),
      value: formatQuota(props.user?.quota ?? 0),
      description: t('Paid and free quota combined'),
      icon: WalletCards,
      tone: 'success',
    },
    {
      label: t('Total Usage'),
      value: formatQuota(props.user?.used_quota ?? 0),
      description: t('Total consumed quota'),
      icon: BarChart3,
      tone: 'info',
    },
    {
      label: t('API Requests'),
      value: (props.user?.request_count ?? 0).toLocaleString(),
      description: t('Total requests made'),
      icon: Activity,
      tone: 'chart-4',
    },
  ]

  return (
    <div className='space-y-3'>
      <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
        <LargeQuotaBlock
          label={t('Paid quota')}
          hint={t('Added by top-up and paid subscription grants')}
          value={props.user?.paid_quota ?? 0}
          icon={Coins}
          tone='success'
          accent='bg-emerald-500/70'
        />
        <LargeQuotaBlock
          label={t('Free quota')}
          hint={t('Granted by check-in and admin rewards')}
          value={props.user?.free_quota ?? 0}
          icon={Gift}
          tone='info'
          accent='bg-sky-500/70'
        />
      </div>

      <div className='grid grid-cols-3 divide-x rounded-lg border'>
        {stats.map((item) => (
          <div
            key={item.label}
            className='min-w-0 px-2.5 py-2.5 sm:px-5 sm:py-4'
          >
            <div className='flex items-center gap-1.5 sm:gap-2.5'>
              <IconBadge tone={item.tone} size='stat'>
                <item.icon />
              </IconBadge>
              <div className='text-muted-foreground truncate text-[11px] font-medium tracking-wider uppercase sm:text-xs'>
                {item.label}
              </div>
            </div>

            <div className='text-foreground mt-1.5 font-mono text-sm font-bold tracking-tight break-all tabular-nums sm:mt-2.5 sm:text-2xl'>
              {item.value}
            </div>
            <div className='text-muted-foreground/60 mt-1 hidden text-xs md:block'>
              {item.description}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
