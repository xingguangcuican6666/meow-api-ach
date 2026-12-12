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

import { Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import { usePersonalChannelMeta } from '../hooks/use-personal-channel-meta'
import { usePersonalChannels } from './personal-channels-provider'

export function PersonalChannelsPrimaryButtons() {
  const { t } = useTranslation()
  const { enabled, maxChannels, isLoading } = usePersonalChannelMeta()
  const { setCurrentRow, setOpen } = usePersonalChannels()

  if (!enabled) return null

  return (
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
  )
}
