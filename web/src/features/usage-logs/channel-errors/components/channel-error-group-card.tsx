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
import { ChevronRight, Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { cn } from '@/lib/utils'

import type { ChannelErrorGroup } from '../types'
import { ModelErrorRow } from './model-error-row'

type ChannelErrorGroupCardProps = {
  group: ChannelErrorGroup
  collapsed: boolean
  onToggle: (channelId: number, collapsed: boolean) => void
  testingModel: string | null
  canTest: boolean
  canEdit: boolean
  onTest: (model: string) => void
  onEdit: (channelId: number) => void
}

export function ChannelErrorGroupCard({
  group,
  collapsed,
  onToggle,
  testingModel,
  canTest,
  canEdit,
  onTest,
  onEdit,
}: ChannelErrorGroupCardProps) {
  const { t } = useTranslation()
  const displayName = group.channelName || `#${group.channelId}`

  return (
    <Collapsible
      open={!collapsed}
      onOpenChange={(open) => onToggle(group.channelId, !open)}
      className='bg-card overflow-hidden rounded-lg border'
    >
      <div className='flex items-center gap-2 px-4 py-3'>
        <CollapsibleTrigger className='group flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-start'>
          <ChevronRight className='text-muted-foreground size-4 shrink-0 transition-transform in-data-panel-open:rotate-90' />
          <span className='truncate font-medium'>{displayName}</span>
          <span className='text-muted-foreground font-mono text-xs'>
            #{group.channelId}
          </span>
          <Badge variant='secondary'>{group.entries.length}</Badge>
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
      </div>
      <CollapsibleContent>
        <div className={cn('divide-y border-t')}>
          {group.entries.map((entry) => (
            <ModelErrorRow
              key={`${entry.channel_id}:${entry.model}`}
              entry={entry}
              testing={testingModel === entry.model}
              canTest={canTest}
              onTest={() => onTest(entry.model)}
            />
          ))}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}
