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

import { Download, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'

import { getPersonalChannels } from '../api'
import { usePersonalChannelMeta } from '../hooks/use-personal-channel-meta'
import { personalChannelSchema } from '../types'
import { usePersonalChannels } from './personal-channels-provider'

export function PersonalChannelsPrimaryButtons() {
  const { t } = useTranslation()
  const { meta, enabled, maxChannels, isLoading } = usePersonalChannelMeta()
  const { setCurrentRow, setOpen } = usePersonalChannels()

  const [showExport, setShowExport] = useState(false)
  const [exporting, setExporting] = useState(false)
  if (!meta) return null

  return (
    <>
      <Button
        type='button'
        variant='outline'
        disabled={exporting}
        onClick={() => setShowExport(true)}
      >
        <Download data-icon='inline-start' />
        {t('Download personal channels')}
      </Button>
      {enabled && (
        <Button
          type='button'
          disabled={isLoading}
          onClick={() => {
            setCurrentRow(null)
            setOpen('create')
          }}
        >
          <Plus data-icon='inline-start' />
          {t('Add personal channel')}
          {maxChannels > 0 && (
            <span className='text-primary-foreground/70 text-xs'>
              {t('limit {{max}}', { max: maxChannels })}
            </span>
          )}
        </Button>
      )}
      <ConfirmDialog
        open={showExport}
        onOpenChange={setShowExport}
        title={t('Download personal channels')}
        desc={t(
          'Download all your personal channels as JSON. API keys are excluded. Custom headers and URLs may contain secrets. Store the file securely.'
        )}
        confirmText={t('Download')}
        isLoading={exporting}
        handleConfirm={async () => {
          setExporting(true)
          try {
            const response = await getPersonalChannels()
            if (!response.success) {
              throw new Error('Personal channels unavailable')
            }
            const channels = personalChannelSchema
              .omit({
                key_set: true,
                group: true,
                test_time: true,
                response_time: true,
                used_quota: true,
                created_time: true,
              })
              .array()
              .parse(response.data)
            if (!channels.length) {
              toast.info(t('No personal channels yet'))
              setShowExport(false)
              return
            }
            const file = new Blob([JSON.stringify(channels, null, 2)], {
              type: 'application/json',
            })
            const url = URL.createObjectURL(file)
            try {
              const link = document.createElement('a')
              link.href = url
              link.download = `personal-channels-${new Date().toISOString().slice(0, 10)}.json`
              link.click()
            } finally {
              setTimeout(() => URL.revokeObjectURL(url), 1000)
            }
            setShowExport(false)
          } catch {
            toast.error(t('Failed to load personal channels'))
          } finally {
            setExporting(false)
          }
        }}
      />
    </>
  )
}
