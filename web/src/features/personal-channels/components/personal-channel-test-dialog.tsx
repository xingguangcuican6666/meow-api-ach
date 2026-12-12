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

import { CheckCircle2, CircleAlert, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { formatResponseTime } from '@/features/channels/lib'
import { handleServerError } from '@/lib/handle-server-error'

import { testPersonalChannel } from '../api'
import { ERROR_MESSAGES } from '../constants'
import type { PersonalChannelTestResult } from '../types'
import { usePersonalChannels } from './personal-channels-provider'

const ENDPOINT_TYPE_OPTIONS = [
  { value: 'auto', label: 'Auto detect (default)' },
  { value: 'openai', label: 'OpenAI (/v1/chat/completions)' },
  { value: 'openai-response', label: 'OpenAI Responses (/v1/responses)' },
  { value: 'anthropic', label: 'Anthropic (/v1/messages)' },
  {
    value: 'gemini',
    label: 'Gemini (/v1beta/models/{model}:generateContent)',
  },
  { value: 'embeddings', label: 'Embeddings (/v1/embeddings)' },
]

const STREAM_INCOMPATIBLE_ENDPOINTS = new Set(['embeddings'])

type PersonalChannelTestDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function PersonalChannelTestDialog(
  props: PersonalChannelTestDialogProps
) {
  const { t } = useTranslation()
  const { currentRow, triggerRefresh } = usePersonalChannels()
  const [endpointType, setEndpointType] = useState('auto')
  const [stream, setStream] = useState(true)
  const [isTesting, setIsTesting] = useState(false)
  const [result, setResult] = useState<PersonalChannelTestResult | null>(null)

  const streamDisabled = STREAM_INCOMPATIBLE_ENDPOINTS.has(endpointType)
  const effectiveStream = stream && !streamDisabled

  const endpointOptions = ENDPOINT_TYPE_OPTIONS.map((option) => ({
    value: option.value,
    label: t(option.label),
  }))

  const handleTest = async () => {
    if (!currentRow) return
    setIsTesting(true)
    setResult(null)
    try {
      const params: {
        model?: string
        endpoint_type?: string
        stream?: boolean
      } = { stream: effectiveStream }
      if (currentRow.test_model) params.model = currentRow.test_model
      if (endpointType !== 'auto') params.endpoint_type = endpointType
      const next = await testPersonalChannel(currentRow.id, params)
      setResult(next)
      if (next.success) {
        toast.success(t('The upstream test passed'))
        triggerRefresh()
      }
    } catch (error) {
      handleServerError(error, t(ERROR_MESSAGES.TEST_FAILED))
    } finally {
      setIsTesting(false)
    }
  }

  const handleOpenChange = (open: boolean) => {
    if (!open) {
      setResult(null)
      setEndpointType('auto')
      setStream(true)
    }
    props.onOpenChange(open)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={handleOpenChange}
      title={
        <span className='inline-flex max-w-full min-w-0 items-center gap-1.5'>
          <span className='shrink-0'>{t('Test personal channel')}:</span>
          <span className='min-w-0 truncate'>{currentRow?.name}</span>
        </span>
      }
      description={t(
        'The test uses this channel only: it calls the upstream with the model configured on the channel.'
      )}
      contentClassName='sm:max-w-xl'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => handleOpenChange(false)}
            disabled={isTesting}
          >
            {t('Close')}
          </Button>
          <Button
            onClick={() => void handleTest()}
            disabled={isTesting || !currentRow}
          >
            {isTesting && <Loader2 className='mr-2 size-4 animate-spin' />}
            {t('Start test')}
          </Button>
        </>
      }
    >
      <div className='grid gap-4 sm:grid-cols-2'>
        <div className='grid gap-2'>
          <Label htmlFor='personal-channel-endpoint'>
            {t('Endpoint Type')}
          </Label>
          <Combobox
            id='personal-channel-endpoint'
            options={endpointOptions}
            value={endpointType}
            onValueChange={(value) => setEndpointType(value ?? 'auto')}
            placeholder={t('Auto detect (default)')}
          />
          <p className='text-muted-foreground text-xs'>
            {t(
              'Override the endpoint used for testing. Leave empty to auto detect.'
            )}
          </p>
        </div>
        <div className='grid gap-2'>
          <Label htmlFor='personal-channel-stream'>{t('Stream Mode')}</Label>
          <div className='flex items-center gap-2'>
            <Switch
              id='personal-channel-stream'
              checked={effectiveStream}
              onCheckedChange={setStream}
              disabled={streamDisabled}
            />
            <span className='text-sm'>
              {effectiveStream ? t('Enabled') : t('Disabled')}
            </span>
          </div>
          <p className='text-muted-foreground text-xs'>
            {streamDisabled
              ? t('This endpoint does not support streaming.')
              : t('Send the test request with stream enabled.')}
          </p>
        </div>
      </div>

      <div className='grid gap-2'>
        <Label>{t('Model')}</Label>
        <p className='text-muted-foreground font-mono text-xs'>
          {currentRow?.test_model ||
            t('No test model configured; the server picks one.')}
        </p>
      </div>

      {result && (
        <div
          role='status'
          className='border-border/60 rounded-lg border p-3 text-sm'
        >
          {result.success ? (
            <div className='text-success flex items-center gap-2'>
              <CheckCircle2 className='size-4 shrink-0' aria-hidden='true' />
              <span>
                {t('Connected in {{time}}', {
                  time: formatResponseTime(
                    Math.round((result.time ?? 0) * 1000),
                    t
                  ),
                })}
              </span>
            </div>
          ) : (
            <div className='text-destructive flex items-start gap-2'>
              <CircleAlert
                className='mt-0.5 size-4 shrink-0'
                aria-hidden='true'
              />
              <span className='break-all'>
                {result.message || t(ERROR_MESSAGES.TEST_FAILED)}
              </span>
            </div>
          )}
        </div>
      )}
    </Dialog>
  )
}
