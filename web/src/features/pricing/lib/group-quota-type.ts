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

/**
 * Wallet quota kinds a group may be restricted to. An empty value means the
 * group spends the free bucket first and then the paid bucket.
 */
export type GroupQuotaType = '' | 'paid' | 'free'

export function normalizeGroupQuotaType(value: unknown): GroupQuotaType {
  if (value === 'paid') return 'paid'
  if (value === 'free') return 'free'
  return ''
}

export function groupQuotaTypeLabel(
  type: GroupQuotaType,
  t: (key: string) => string
): string {
  switch (type) {
    case 'paid':
      return t('Paid quota only')
    case 'free':
      return t('Free quota only')
    default:
      return t('Free quota first')
  }
}
