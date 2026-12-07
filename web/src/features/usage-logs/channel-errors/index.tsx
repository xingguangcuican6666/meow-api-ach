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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, RefreshCw, ShieldOff } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { getChannel } from '@/features/channels/api'
import { ChannelsProvider } from '@/features/channels/components/channels-provider'
import { ChannelMutateDrawer } from '@/features/channels/components/drawers/channel-mutate-drawer'
import {
  handleDisableChannel,
  handleEnableChannel,
  handleTestChannel,
} from '@/features/channels/lib'
import type { Channel } from '@/features/channels/types'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import {
  ADMIN_PERMISSION_ACTIONS,
  ADMIN_PERMISSION_RESOURCES,
  hasPermission,
} from '@/lib/admin-permissions'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { channelLastErrorsQueryKey, getChannelLastErrors } from './api'
import { ChannelErrorGroupCard } from './components/channel-error-group-card'
import {
  readCollapsedChannelIds,
  writeCollapsedChannelIds,
} from './lib/collapse-state'
import { groupChannelLastErrors } from './lib/group'
import {
  mergeRetainedChannels,
  retainDisabledChannel,
  type ChannelDisableEntry,
} from './lib/retained-disable'
import type { ChannelErrorGroup } from './types'

export function ChannelErrors() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.auth.user)
  const canManage = (user?.role ?? ROLE.GUEST) >= ROLE.ADMIN
  const visible = useIsSidebarModuleVisible('/usage-logs/errors')
  const canEdit = hasPermission(
    user,
    ADMIN_PERMISSION_RESOURCES.CHANNEL,
    ADMIN_PERMISSION_ACTIONS.WRITE
  )
  const canTest = hasPermission(
    user,
    ADMIN_PERMISSION_RESOURCES.CHANNEL,
    ADMIN_PERMISSION_ACTIONS.OPERATE
  )

  const [collapsedIds, setCollapsedIds] = useState<Set<number>>(() =>
    readCollapsedChannelIds()
  )
  const [testingPair, setTestingPair] = useState<{
    channelId: number
    model: string
  } | null>(null)
  const [editingChannel, setEditingChannel] = useState<Channel | null>(null)
  const [disablingGroup, setDisablingGroup] =
    useState<ChannelErrorGroup | null>(null)
  const [isDisabling, setIsDisabling] = useState(false)
  const [enablingChannelId, setEnablingChannelId] = useState<number | null>(
    null
  )
  // Channels disabled on this page while their rows were visible. The backend
  // clears their error rows, but their cards stay until the operator leaves
  // the page so a disable can be undone in place.
  const [retainedGroups, setRetainedGroups] = useState<
    Record<number, ChannelDisableEntry>
  >({})

  useEffect(() => {
    writeCollapsedChannelIds(collapsedIds)
  }, [collapsedIds])

  const query = useQuery({
    queryKey: channelLastErrorsQueryKey,
    queryFn: getChannelLastErrors,
    enabled: canManage && visible,
    refetchOnWindowFocus: true,
  })

  const { groups, retained: shownRetained } = useMemo(
    () =>
      mergeRetainedChannels(
        groupChannelLastErrors(query.data?.items ?? []),
        retainedGroups
      ),
    [query.data?.items, retainedGroups]
  )

  const handleToggle = useCallback((channelId: number, collapsed: boolean) => {
    setCollapsedIds((prev) => {
      const next = new Set(prev)
      if (collapsed) {
        next.add(channelId)
      } else {
        next.delete(channelId)
      }
      return next
    })
  }, [])

  const handleTest = useCallback(
    (channelId: number, channelName: string, model: string) => {
      setTestingPair({ channelId, model })
      void handleTestChannel(channelId, {
        channelName,
        testModel: model,
        // The toast comes from handleTestChannel; the list refreshes right
        // after the backend records the outcome.
      }).finally(() => {
        setTestingPair(null)
        void queryClient.invalidateQueries({
          queryKey: channelLastErrorsQueryKey,
        })
      })
    },
    [queryClient]
  )

  const handleEdit = useCallback(async (channelId: number) => {
    try {
      const response = await getChannel(channelId)
      if (response.success && response.data) {
        setEditingChannel(response.data)
      }
    } catch {
      // The drawer cannot open without the channel row; the toast from the
      // request already explains the failure.
    }
  }, [])

  const handleConfirmDisable = useCallback(async () => {
    if (!disablingGroup) {
      return
    }
    setIsDisabling(true)
    try {
      await handleDisableChannel(disablingGroup.channelId, queryClient)
      setRetainedGroups((prev) => retainDisabledChannel(prev, disablingGroup))
    } finally {
      setIsDisabling(false)
      setDisablingGroup(null)
      void queryClient.invalidateQueries({
        queryKey: channelLastErrorsQueryKey,
      })
    }
  }, [disablingGroup, queryClient])

  const handleEnable = useCallback(
    async (channelId: number) => {
      setEnablingChannelId(channelId)
      try {
        await handleEnableChannel(channelId, queryClient)
        // The channel is live again; drop the retained card. A channel that
        // already failed again reappears from the refreshed live list.
        setRetainedGroups((prev) => {
          if (!(channelId in prev)) {
            return prev
          }
          const next = { ...prev }
          delete next[channelId]
          return next
        })
      } finally {
        setEnablingChannelId(null)
        void queryClient.invalidateQueries({
          queryKey: channelLastErrorsQueryKey,
        })
      }
    },
    [queryClient]
  )

  if (!canManage || !visible) {
    return (
      <EmptyState
        icon={ShieldOff}
        title={t('Channel error list is disabled')}
        description={t(
          'Enable the Channel Errors module in your sidebar settings to see it.'
        )}
      />
    )
  }

  const renderContent = () => {
    if (query.isLoading) {
      return <LoadingState />
    }
    if (query.isError) {
      return (
        <ErrorState
          title={t('Failed to load channel errors')}
          onRetry={() => void query.refetch()}
        />
      )
    }
    if (groups.length === 0) {
      return (
        <EmptyState
          icon={KeyRound}
          title={t('No channel errors')}
          description={t(
            'Every channel model succeeded on its most recent call.'
          )}
        />
      )
    }
    return (
      <div className='flex flex-col gap-3'>
        {groups.map((group) => {
          // A channel that failed again after being re-enabled is live, so
          // the live rows win even while its retained entry is still around.
          const retained = shownRetained[group.channelId]
          return (
            <ChannelErrorGroupCard
              key={group.channelId}
              group={group}
              collapsed={collapsedIds.has(group.channelId)}
              onToggle={handleToggle}
              testingModel={
                testingPair?.channelId === group.channelId
                  ? testingPair.model
                  : null
              }
              isDisabling={
                isDisabling && disablingGroup?.channelId === group.channelId
              }
              disabled={retained !== undefined}
              isEnabling={enablingChannelId === group.channelId}
              canTest={canTest}
              canEdit={canEdit}
              onTest={(model) =>
                handleTest(group.channelId, group.channelName, model)
              }
              onEdit={(channelId) => void handleEdit(channelId)}
              onDisable={() => setDisablingGroup(group)}
              onEnable={(channelId) => void handleEnable(channelId)}
            />
          )
        })}
      </div>
    )
  }

  return (
    <ChannelsProvider>
      <div className='flex h-full min-h-0 flex-col gap-3'>
        <div className='flex items-center justify-between gap-2'>
          <span className='text-muted-foreground text-sm'>
            {t(
              'Each row is the latest failed upstream attempt of a channel model; it disappears once that model succeeds again.'
            )}
          </span>
          <Button
            size='sm'
            variant='outline'
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            <RefreshCw
              className={`size-3.5 ${query.isFetching ? 'animate-spin' : ''}`}
            />
            {t('Refresh')}
          </Button>
        </div>

        <div className='min-h-0 flex-1 overflow-auto pe-1'>
          {renderContent()}
        </div>
      </div>

      <ChannelMutateDrawer
        open={editingChannel !== null}
        onOpenChange={(open) => {
          if (!open) {
            setEditingChannel(null)
          }
        }}
        currentRow={editingChannel}
      />

      <ConfirmDialog
        open={disablingGroup !== null}
        onOpenChange={(open) => {
          if (!open && !isDisabling) {
            setDisablingGroup(null)
          }
        }}
        title={t('Disable channel?')}
        desc={t(
          'This stops routing new requests to the channel until it is enabled again.'
        )}
        destructive
        confirmText={t('Disable')}
        isLoading={isDisabling}
        handleConfirm={() => void handleConfirmDisable()}
      >
        {disablingGroup && (
          <p className='text-sm font-medium'>
            {disablingGroup.channelName
              ? `${disablingGroup.channelName} #${disablingGroup.channelId}`
              : `#${disablingGroup.channelId}`}
          </p>
        )}
      </ConfirmDialog>
    </ChannelsProvider>
  )
}
