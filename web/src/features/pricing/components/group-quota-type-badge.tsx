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
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

import {
  groupQuotaTypeLabel,
  normalizeGroupQuotaType,
  type GroupQuotaType,
} from '../lib/group-quota-type'

interface GroupQuotaTypeBadgeProps {
  type: GroupQuotaType
  className?: string
}

export function GroupQuotaTypeBadge(props: GroupQuotaTypeBadgeProps) {
  const { t } = useTranslation()
  const type = normalizeGroupQuotaType(props.type)
  return (
    <Badge
      variant='outline'
      className={cn(
        'gap-1 px-1.5 py-0 text-[11px] font-medium',
        type === 'paid' && 'border-emerald-500/40 text-emerald-600',
        type === 'free' && 'border-sky-500/40 text-sky-600',
        type === '' && 'text-muted-foreground',
        props.className
      )}
    >
      {groupQuotaTypeLabel(type, t)}
    </Badge>
  )
}
