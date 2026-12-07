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
import { ChevronRight, Loader2, Pencil, Power, PowerOff } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import type { ChannelErrorGroup } from '../types'
import { ModelErrorRow } from './model-error-row'

type ChannelErrorGroupCardProps = {
  group: ChannelErrorGroup
  collapsed: boolean
  onToggle: (channelId: number, collapsed: boolean) => void
  testingModel: string | null
  isDisabling: boolean
  canTest: boolean
  canEdit: boolean
  onTest: (model: string) => void
  onEdit: (channelId: number) => void
  onDisable: (channelId: number) => void
  disabled: boolean
  isEnabling: boolean
  onEnable: (channelId: number) => void
}

export function ChannelErrorGroupCard({
  group,
  collapsed,
  onToggle,
  testingModel,
  isDisabling,
  canTest,
  canEdit,
  onTest,
  onEdit,
  onDisable,
  disabled,
  isEnabling,
  onEnable,
}: ChannelErrorGroupCardProps) {
  const { t } = useTranslation()
  const displayName = group.channelName || `#${group.channelId}`

  return (
    <Collapsible
      open={!collapsed}
      onOpenChange={(open) => onToggle(group.channelId, !open)}
      className={cn(
        'bg-card overflow-hidden rounded-lg border',
        disabled && 'opacity-80'
      )}
    >
      <div className='flex items-center gap-2 px-4 py-3'>
        <CollapsibleTrigger className='group flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-start'>
          <ChevronRight className='text-muted-foreground size-4 shrink-0 transition-transform in-data-panel-open:rotate-90' />
          <span className='truncate font-medium'>{displayName}</span>
          <span className='text-muted-foreground font-mono text-xs'>
            #{group.channelId}
          </span>
          <Badge variant='secondary'>{group.entries.length}</Badge>
          {disabled ? <Badge variant='outline'>{t('Disabled')}</Badge> : null}
        </CollapsibleTrigger>
        <Button
          size='sm'
          variant='ghost'
          disabled={!canEdit}
          onClick={() => onEdit(group.channelId)}
        >
          <Pencil className='size-3.5' />
          {t('Edit')}
        </Button>
        {disabled ? (
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  size='sm'
                  variant='outline'
                  disabled={!canEdit || isEnabling}
                  onClick={() => onEnable(group.channelId)}
                />
              }
            >
              {isEnabling ? (
                <Loader2 className='size-3.5 animate-spin' />
              ) : (
                <Power className='size-3.5' />
              )}
              {t('Enable')}
            </TooltipTrigger>
            <TooltipContent side='top'>
              {t(
                'Turn this channel back on; its error rows stay cleared until it fails again.'
              )}
            </TooltipContent>
          </Tooltip>
        ) : (
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  size='sm'
                  variant='ghost'
                  className='text-destructive hover:text-destructive'
                  disabled={!canEdit || isDisabling}
                  onClick={() => onDisable(group.channelId)}
                />
              }
            >
              {isDisabling ? (
                <Loader2 className='size-3.5 animate-spin' />
              ) : (
                <PowerOff className='size-3.5' />
              )}
              {t('Disable')}
            </TooltipTrigger>
            <TooltipContent side='top'>
              {t('Disable this channel and stop routing new requests to it.')}
            </TooltipContent>
          </Tooltip>
        )}
      </div>
      <CollapsibleContent>
        <div className={cn('divide-y border-t')}>
          {group.entries.map((entry) => (
            <ModelErrorRow
              key={`${entry.channel_id}:${entry.model}`}
              entry={entry}
              testing={testingModel === entry.model}
              isDisabling={isDisabling}
              canTest={canTest}
              canEdit={canEdit}
              onTest={() => onTest(entry.model)}
              onDisable={() => onDisable(group.channelId)}
              disabled={disabled}
              isEnabling={isEnabling}
              onEnable={() => onEnable(group.channelId)}
            />
          ))}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}
