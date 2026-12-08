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

import { Button } from '@/components/ui/button'
import { useConsoleMode } from '@/context/console-mode-provider'
import { cn } from '@/lib/utils'

/**
 * Switches between the classic console and the relay-ui console. The choice is
 * persisted, so the next visit opens in the same console.
 */
export function ConsoleModeToggle(props: { className?: string }) {
  const { t } = useTranslation()
  const { isRelay, toggleMode } = useConsoleMode()
  const label = isRelay
    ? t('Back to classic console')
    : t('Try the new console')

  return (
    <Button
      type='button'
      variant='ghost'
      size='sm'
      onClick={toggleMode}
      aria-pressed={isRelay}
      title={label}
      className={cn(
        'h-8 rounded-lg px-2.5 text-xs font-medium',
        isRelay && 'bg-accent text-accent-foreground',
        props.className
      )}
    >
      <span className='hidden sm:inline'>{label}</span>
      <span className='sm:hidden'>{t('Console')}</span>
    </Button>
  )
}
