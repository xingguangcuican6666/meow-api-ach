/*
Copyright (C) 2023-2026 xingguangcuican6666

This file is part of new-api, which is licensed under the GNU Affero General
Public License v3.0. Original project: https://github.com/QuantumNous/new-api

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
*/

import { useQuery } from '@tanstack/react-query'
import { Pencil, Play, Server, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { DataTableRowActionMenu } from '@/components/data-table/core/row-action-menu'
import { StatusBadge } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
} from '@/components/ui/dropdown-menu'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { ChannelTypeLogo } from '@/features/channels/components/channel-type-badge'
import { CHANNEL_STATUS_CONFIG } from '@/features/channels/constants'
import {
  formatResponseTime,
  getChannelTypeLabel,
  parseModelsList,
} from '@/features/channels/lib'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getPersonalChannels } from '../api'
import { ERROR_MESSAGES, PERSONAL_CHANNELS_QUERY_KEY } from '../constants'
import { usePersonalChannelMeta } from '../hooks/use-personal-channel-meta'
import type { PersonalChannel } from '../types'
import { usePersonalChannels } from './personal-channels-provider'

const PERSONAL_CHANNEL_SKELETON_IDS = Array.from(
  { length: 3 },
  (_, index) => `personal-channel-skeleton-${index + 1}`
)

function PersonalChannelCard(props: {
  channel: PersonalChannel
  enabled: boolean
}) {
  const { t } = useTranslation()
  const { setOpen, setCurrentRow } = usePersonalChannels()
  const channel = props.channel
  const statusConfig =
    CHANNEL_STATUS_CONFIG[
      channel.status as keyof typeof CHANNEL_STATUS_CONFIG
    ] ?? CHANNEL_STATUS_CONFIG[0]
  const models = parseModelsList(channel.models)

  return (
    <Card data-card-hover='false' className='gap-3 p-4'>
      <div className='flex items-start justify-between gap-3'>
        <div className='flex min-w-0 items-start gap-3'>
          <span className='bg-muted flex size-10 shrink-0 items-center justify-center rounded-md border'>
            <ChannelTypeLogo type={channel.type} size={22} />
          </span>
          <div className='min-w-0 space-y-1'>
            <h4 className='truncate text-sm font-semibold'>{channel.name}</h4>
            <p className='text-muted-foreground truncate font-mono text-xs'>
              {channel.base_url || t(getChannelTypeLabel(channel.type))}
            </p>
          </div>
        </div>
        <div className='flex shrink-0 items-center gap-2'>
          <StatusBadge
            label={t(statusConfig.label)}
            variant={statusConfig.variant}
            copyable={false}
          />
          <DataTableRowActionMenu
            ariaLabel={t('Open menu')}
            contentClassName='w-[200px]'
            modal={false}
          >
            <DropdownMenuItem
              disabled={!props.enabled}
              onClick={() => {
                setCurrentRow(channel)
                setOpen('update')
              }}
            >
              {t('Edit')}
              <DropdownMenuShortcut>
                <Pencil size={16} />
              </DropdownMenuShortcut>
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() => {
                setCurrentRow(channel)
                setOpen('test')
              }}
            >
              {t('Test')}
              <DropdownMenuShortcut>
                <Play size={16} />
              </DropdownMenuShortcut>
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onClick={() => {
                setCurrentRow(channel)
                setOpen('delete')
              }}
              className='text-destructive focus:text-destructive'
            >
              {t('Delete')}
              <DropdownMenuShortcut>
                <Trash2 size={16} />
              </DropdownMenuShortcut>
            </DropdownMenuItem>
          </DataTableRowActionMenu>
        </div>
      </div>

      <div className='flex flex-wrap items-center gap-1.5'>
        <Badge variant='outline'>
          {t('{{count}} models', { count: models.length })}
        </Badge>
        <Badge variant='outline'>
          {formatResponseTime(channel.response_time, t)}
        </Badge>
        {channel.key_set && (
          <Badge variant='secondary'>{t('Credential on file')}</Badge>
        )}
      </div>
    </Card>
  )
}

export function PersonalChannelsList() {
  const { t } = useTranslation()
  const { enabled, maxChannels } = usePersonalChannelMeta()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const query = useQuery({
    queryKey: [...PERSONAL_CHANNELS_QUERY_KEY, userId],
    queryFn: async () => requireServerSuccess(await getPersonalChannels()),
  })

  if (query.isPending) {
    return (
      <div
        role='status'
        aria-label={t('Loading...')}
        className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'
      >
        {PERSONAL_CHANNEL_SKELETON_IDS.map((id) => (
          <Skeleton key={id} className='h-32 w-full rounded-xl' />
        ))}
      </div>
    )
  }

  if (query.isError) {
    return (
      <div
        role='alert'
        className='flex flex-col items-center justify-center gap-3 py-12'
      >
        <span className='text-destructive text-sm'>
          {t(ERROR_MESSAGES.LOAD_FAILED)}
        </span>
        <Button
          type='button'
          variant='outline'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          {t('Retry')}
        </Button>
      </div>
    )
  }

  const channels = query.data.data ?? []

  if (!channels.length) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant='icon'>
            <Server className='size-6' />
          </EmptyMedia>
          <EmptyTitle>{t('No personal channels yet')}</EmptyTitle>
          <EmptyDescription>
            {t(
              'Add your own upstream key to route requests through a provider you control.'
            )}
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <div className='flex flex-col gap-3'>
      {maxChannels > 0 && (
        <p className='text-muted-foreground text-xs' role='status'>
          {t('{{used}} of {{max}} personal channels used', {
            used: channels.length,
            max: maxChannels,
          })}
        </p>
      )}
      <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'>
        {channels.map((channel) => (
          <PersonalChannelCard
            key={channel.id}
            channel={channel}
            enabled={enabled}
          />
        ))}
      </div>
    </div>
  )
}
