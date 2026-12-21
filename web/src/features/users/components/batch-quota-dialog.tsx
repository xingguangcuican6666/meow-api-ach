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
import { useMutation } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { parseQuotaFromDollars } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { adjustUsersQuotaBatch } from '../api'
import type {
  QuotaAdjustMode,
  UserQuotaBatchFailureReason,
  UserQuotaBatchResult,
} from '../types'

type QuotaBucketChoice = 'default' | 'paid' | 'free'

const FAILURE_REASON_LABELS: Record<UserQuotaBatchFailureReason, string> = {
  invalid_parameters: 'Invalid amount or mode',
  permission_denied: 'Not allowed for this user',
  target_not_found: 'User no longer exists',
  quota_limit_exceeded: 'Quota limit exceeded',
  database_error: 'Temporary database error',
}

function emptyDraft() {
  return {
    mode: 'add' as QuotaAdjustMode,
    bucket: 'default' as QuotaBucketChoice,
    amount: '',
  }
}

interface BatchQuotaDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Users the adjustment applies to. The caller owns the table selection. */
  users: Array<{ id: number; username?: string }>
  onSuccess?: () => void
}

/**
 * Applies one quota adjustment (mode, bucket and amount) to every selected
 * user. Mirrors the single-user quota dialog, but reports a per-user result
 * instead of a single balance, because each target commits on its own.
 */
export function BatchQuotaDialog(props: BatchQuotaDialogProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(emptyDraft)
  const [result, setResult] = useState<UserQuotaBatchResult | null>(null)

  const { meta: currencyMeta } = getCurrencyDisplay()
  const currencyLabel = getCurrencyLabel()
  const tokensOnly = currencyMeta.kind === 'tokens'
  const amountValue = Number.parseFloat(draft.amount) || 0
  const quotaValue = parseQuotaFromDollars(Math.abs(amountValue))

  const complete =
    props.users.length > 0 &&
    (draft.mode === 'override' ? draft.amount !== '' : quotaValue > 0)

  const adjust = useMutation({
    mutationFn: async () => {
      const value = parseQuotaFromDollars(amountValue)
      return requireServerSuccess(
        await adjustUsersQuotaBatch({
          user_ids: props.users.map((user) => user.id),
          mode: draft.mode,
          value: draft.mode === 'override' ? value : Math.abs(value),
          quota_type: draft.bucket === 'default' ? undefined : draft.bucket,
        })
      ).data as UserQuotaBatchResult
    },
    onSuccess: (data) => {
      setResult(data)
      if (data.failed > 0) {
        toast.error(
          t('{{succeeded}} adjusted, {{failed}} failed', {
            succeeded: data.succeeded,
            failed: data.failed,
          })
        )
      } else {
        toast.success(t('Quota adjusted successfully'))
      }
      props.onSuccess?.()
    },
    onError: (error) => {
      handleServerError(error, t('Failed to adjust quota'))
    },
  })

  const close = () => {
    if (adjust.isPending) return
    setDraft(emptyDraft())
    setResult(null)
    props.onOpenChange(false)
  }

  const failedItems = useMemo(
    () => (result?.items ?? []).filter((item) => !item.ok),
    [result]
  )

  const preview = () => {
    const val = quotaValue
    switch (draft.mode) {
      case 'add':
        return t('Add {{amount}} to each selected user', {
          amount: `${currencyLabel} ${Math.abs(amountValue)}`,
        })
      case 'subtract':
        return t('Subtract {{amount}} from each selected user', {
          amount: `${currencyLabel} ${Math.abs(amountValue)}`,
        })
      case 'override':
        return t('Set the quota of each selected user to {{amount}}', {
          amount: `${currencyLabel} ${amountValue}`,
        })
      default:
        return String(val)
    }
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) close()
        else props.onOpenChange(true)
      }}
      title={t('Adjust quota for selected users')}
      description={t(
        'The same adjustment is applied to every selected user. Each user is saved separately.'
      )}
      contentHeight='min(72vh, 760px)'
      footer={
        <>
          <Button variant='outline' disabled={adjust.isPending} onClick={close}>
            {result ? t('Close') : t('Cancel')}
          </Button>
          {!result ? (
            <Button
              disabled={!complete || adjust.isPending}
              onClick={() => adjust.mutate()}
            >
              {adjust.isPending ? t('Processing...') : t('Confirm')}
            </Button>
          ) : null}
        </>
      }
    >
      <div className='flex flex-col gap-4'>
        <div className='text-muted-foreground flex flex-col gap-1 text-xs'>
          <span>
            {t('Selected users: {{count}}', { count: props.users.length })}
          </span>
          {props.users.length > 0 ? (
            <span className='truncate'>
              {props.users
                .map((user) => user.username || `#${user.id}`)
                .join(', ')}
            </span>
          ) : null}
        </div>

        {result ? (
          <div className='flex flex-col gap-2'>
            <p className='text-sm font-medium'>
              {t('{{succeeded}} adjusted, {{failed}} failed', {
                succeeded: result.succeeded,
                failed: result.failed,
              })}
            </p>
            {failedItems.length > 0 ? (
              <ul className='text-muted-foreground flex flex-col gap-0.5 text-xs'>
                {failedItems.map((item) => (
                  <li key={item.user_id}>
                    {item.username || `#${item.user_id}`}:{' '}
                    {item.message
                      ? t(FAILURE_REASON_LABELS[item.message])
                      : t('Unknown error')}
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        ) : (
          <>
            <div className='text-muted-foreground text-sm'>{preview()}</div>

            <div className='space-y-2'>
              <Label>{t('Mode')}</Label>
              <div className='flex gap-1'>
                {(['add', 'subtract', 'override'] as const).map((m) => (
                  <Button
                    key={m}
                    type='button'
                    variant='outline'
                    size='sm'
                    className={cn(
                      draft.mode === m &&
                        'bg-primary text-primary-foreground hover:bg-primary/90 hover:text-primary-foreground'
                    )}
                    onClick={() =>
                      setDraft((current) => ({
                        ...current,
                        mode: m,
                        amount: '',
                      }))
                    }
                  >
                    {m === 'add' && t('Add')}
                    {m === 'subtract' && t('Subtract')}
                    {m === 'override' && t('Override')}
                  </Button>
                ))}
              </div>
            </div>

            <div className='space-y-2'>
              <Label>{t('Quota type')}</Label>
              <Select
                value={draft.bucket}
                onValueChange={(value) =>
                  setDraft((current) => ({
                    ...current,
                    bucket: value as QuotaBucketChoice,
                  }))
                }
              >
                <SelectTrigger aria-label={t('Quota type')} className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectItem value='default'>
                    {t('Default (automatic)')}
                  </SelectItem>
                  <SelectItem value='paid'>{t('Paid quota')}</SelectItem>
                  <SelectItem value='free'>{t('Free quota')}</SelectItem>
                </SelectContent>
              </Select>
              <p className='text-muted-foreground text-xs'>
                {draft.bucket === 'default'
                  ? t(
                      'Grants go to free quota; deductions take free quota first.'
                    )
                  : t('Only the selected quota type is changed.')}
              </p>
            </div>

            <div className='space-y-2'>
              <Label>
                {t('Amount')} ({currencyLabel})
              </Label>
              <Input
                type='number'
                step={tokensOnly ? 1 : 0.000001}
                min={draft.mode === 'override' ? undefined : 0}
                placeholder={
                  tokensOnly
                    ? t('Enter amount in tokens')
                    : t('Enter amount in {{currency}}', {
                        currency: currencyLabel,
                      })
                }
                value={draft.amount}
                onChange={(event) =>
                  setDraft((current) => ({
                    ...current,
                    amount: event.target.value,
                  }))
                }
              />
            </div>
          </>
        )}
      </div>
    </Dialog>
  )
}
