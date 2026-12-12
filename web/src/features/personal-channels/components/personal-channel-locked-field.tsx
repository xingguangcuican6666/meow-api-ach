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

import { Lock } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'

/**
 * Renders a field the operator kept out of the user's hands. The value shown is
 * the operator-assigned one: the server never lets the form write it, so a
 * disabled input would still suggest the user could change it later.
 */
export function PersonalChannelLockedField(props: {
  label: string
  value?: ReactNode
  hint?: string
}) {
  const { t } = useTranslation()
  return (
    <div className='grid gap-2'>
      <Label className='text-muted-foreground flex items-center gap-1.5'>
        <Lock className='size-3.5 shrink-0' aria-hidden='true' />
        {props.label}
      </Label>
      <div className='border-border/60 bg-muted/30 text-muted-foreground min-h-9 rounded-md border border-dashed px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap'>
        {props.value ?? '—'}
      </div>
      <p className='text-muted-foreground text-xs'>
        {props.hint ?? t('Managed by the administrator')}
      </p>
    </div>
  )
}
