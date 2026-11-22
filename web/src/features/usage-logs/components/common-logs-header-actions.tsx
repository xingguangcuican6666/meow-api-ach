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
import { Eye, EyeOff } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import {
  AUTO_REFRESH_INTERVAL_MAX_SECONDS,
  AUTO_REFRESH_INTERVAL_MIN_SECONDS,
} from '../constants'
import { CommonLogsStats } from './common-logs-stats'
import { useUsageLogsContext } from './usage-logs-provider'

/**
 * Page-header actions for the Common Logs view: live usage stats plus a
 * toggle for masking sensitive values (token names, usernames, group names,
 * and the quota figure shown in stats). Both controls live in the page
 * header so the toolbar below stays focused on filter inputs and form
 * actions only.
 */
export function CommonLogsHeaderActions() {
  const { t } = useTranslation()
  const {
    sensitiveVisible,
    setSensitiveVisible,
    autoRefresh,
    setAutoRefresh,
    autoRefreshInterval,
    setAutoRefreshInterval,
  } = useUsageLogsContext()
  const autoRefreshId = useId()
  const intervalId = useId()
  const [intervalText, setIntervalText] = useState(String(autoRefreshInterval))

  const handleIntervalChange = (raw: string) => {
    setIntervalText(raw)
    setAutoRefreshInterval(raw.trim() ? Number(raw) : null)
  }

  return (
    <div className='flex flex-wrap items-center gap-2'>
      <CommonLogsStats />
      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              variant='ghost'
              size='icon'
              onClick={() => setSensitiveVisible(!sensitiveVisible)}
              aria-label={sensitiveVisible ? t('Hide') : t('Show')}
              className='text-muted-foreground hover:text-foreground size-7'
            />
          }
        >
          {sensitiveVisible ? <Eye /> : <EyeOff />}
        </TooltipTrigger>
        <TooltipContent>
          {sensitiveVisible ? t('Hide') : t('Show')}
        </TooltipContent>
      </Tooltip>
      <div className='flex items-center gap-2'>
        <Switch
          id={autoRefreshId}
          size='sm'
          checked={autoRefresh}
          onCheckedChange={setAutoRefresh}
        />
        <Label
          htmlFor={autoRefreshId}
          className='text-muted-foreground text-xs'
        >
          {t('Auto refresh')}
        </Label>
        <InputGroup className='w-[5.5rem]'>
          <InputGroupInput
            id={intervalId}
            type='number'
            inputMode='numeric'
            min={AUTO_REFRESH_INTERVAL_MIN_SECONDS}
            max={AUTO_REFRESH_INTERVAL_MAX_SECONDS}
            step={1}
            value={intervalText}
            aria-label={t('Auto refresh interval')}
            disabled={!autoRefresh}
            onChange={(e) => handleIntervalChange(e.target.value)}
            onBlur={() => setIntervalText(String(autoRefreshInterval))}
            className='text-xs'
          />
          <InputGroupAddon align='inline-end'>
            <InputGroupText>{t('seconds')}</InputGroupText>
          </InputGroupAddon>
        </InputGroup>
      </div>
    </div>
  )
}
