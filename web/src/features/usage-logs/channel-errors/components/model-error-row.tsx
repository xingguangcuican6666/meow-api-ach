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
import { Check, Copy, FlaskConical, Loader2, Power, PowerOff } from 'lucide-react'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { formatTimestampRelative } from '@/lib/format'

import type { ChannelLastError } from '../types'

type ModelErrorRowProps = {
  entry: ChannelLastError
  testing: boolean
  isDisabling: boolean
  canTest: boolean
  canEdit: boolean
  onTest: () => void
  onDisable: () => void
  disabled: boolean
  isEnabling: boolean
  onEnable: () => void
}

export function ModelErrorRow({
  entry,
  testing,
  isDisabling,
  canTest,
  canEdit,
  onTest,
  onDisable,
  disabled,
  isEnabling,
  onEnable,
}: ModelErrorRowProps) {
  const { t } = useTranslation()
  const { copiedText, copyToClipboard } = useCopyToClipboard()

  const handleCopyRequestId = useCallback(() => {
    if (entry.request_id) {
      void copyToClipboard(entry.request_id)
    }
  }, [copyToClipboard, entry.request_id])

  return (
    <div className='flex flex-col gap-2 px-4 py-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='font-mono text-sm font-medium'>{entry.model}</span>
        {entry.origin_model && entry.origin_model !== entry.model && (
          <span className='text-muted-foreground text-xs'>
            {t('Requested as {{model}}', { model: entry.origin_model })}
          </span>
        )}
        {entry.status_code > 0 && (
          <Badge variant='destructive'>{entry.status_code}</Badge>
        )}
        {entry.error_code && (
          <Badge variant='outline' className='font-mono'>
            {entry.error_code}
          </Badge>
        )}
        <span className='text-muted-foreground text-xs'>
          {formatTimestampRelative(entry.failed_at)}
        </span>
        <div className='ms-auto flex items-center gap-1'>
          {entry.request_id && (
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    size='icon'
                    variant='ghost'
                    className='size-7'
                    onClick={handleCopyRequestId}
                    aria-label={t('Copy request id')}
                  >
                    {copiedText === entry.request_id ? (
                      <Check className='size-3.5' />
                    ) : (
                      <Copy className='size-3.5' />
                    )}
                  </Button>
                }
              />
              <TooltipContent>{t('Copy request id')}</TooltipContent>
            </Tooltip>
          )}
          <Button
            size='sm'
            variant='outline'
            disabled={!canTest || testing}
            onClick={onTest}
          >
            {testing ? (
              <Loader2 className='size-3.5 animate-spin' />
            ) : (
              <FlaskConical className='size-3.5' />
            )}
            {t('Test')}
          </Button>
          {disabled ? (
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={!canEdit || isEnabling}
                    onClick={onEnable}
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
                    variant='outline'
                    className='text-destructive hover:text-destructive'
                    disabled={!canEdit || isDisabling}
                    onClick={onDisable}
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
      </div>
      {entry.message && (
        <pre className='bg-muted/50 text-muted-foreground max-h-32 overflow-auto rounded-md p-2 font-mono text-xs break-words whitespace-pre-wrap'>
          {entry.message}
        </pre>
      )}
      {entry.request_id && (
        <span className='text-muted-foreground font-mono text-[11px] break-all'>
          {entry.request_id}
          {entry.upstream_request_id && ` → ${entry.upstream_request_id}`}
        </span>
      )}
    </div>
  )
}
