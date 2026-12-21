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
import { ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { TitledCard } from '@/components/ui/titled-card'
import { useStatus } from '@/hooks/use-status'
import { formatTimestampToDate } from '@/lib/format'

import { parseUserSettings } from '../lib'
import type { UserProfile } from '../types'

type LegalComplianceCardProps = {
  profile: UserProfile | null
}

function shortVersion(version?: string): string {
  return version ? version.slice(0, 12) : ''
}

function acceptedLabel(
  accepted: string,
  isPrivileged: boolean,
  t: (key: string) => string
): string {
  if (accepted) return `${t('Accepted version')}: ${accepted}`
  return isPrivileged
    ? t('Not required for administrators')
    : t('Not accepted yet')
}

/**
 * Shows which legal document versions the account has accepted and which are
 * currently published. Administrators are never asked, so they simply see the
 * published version with an explanatory note.
 */
export function LegalComplianceCard(props: LegalComplianceCardProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const versions = status?.legal_versions
  const settings = parseUserSettings(props.profile?.setting)
  const isPrivileged = (props.profile?.role ?? 0) >= 10

  const agreementEnabled = Boolean(versions?.agreement.enabled)
  const privacyEnabled = Boolean(versions?.privacy.enabled)
  if (!agreementEnabled && !privacyEnabled) return null

  const rows = [
    {
      key: 'agreement',
      label: t('User Agreement'),
      enabled: agreementEnabled,
      current: shortVersion(versions?.agreement.version),
      accepted: shortVersion(settings.legal_agreement_version),
    },
    {
      key: 'privacy',
      label: t('Privacy Policy'),
      enabled: privacyEnabled,
      current: shortVersion(versions?.privacy.version),
      accepted: shortVersion(settings.legal_privacy_version),
    },
  ].filter((row) => row.enabled)

  return (
    <TitledCard
      title={t('Legal & Compliance')}
      description={t('Which document versions this account has accepted')}
      icon={<ShieldCheck className='h-4 w-4' />}
      iconTone='chart-2'
      disableHoverEffect
    >
      <div className='flex flex-col gap-3'>
        {rows.map((row) => {
          const upToDate = row.accepted !== '' && row.accepted === row.current
          return (
            <div
              key={row.key}
              className='flex flex-wrap items-center justify-between gap-2'
            >
              <a
                href={
                  row.key === 'agreement' ? '/user-agreement' : '/privacy-policy'
                }
                target='_blank'
                rel='noopener noreferrer'
                className='text-primary text-sm hover:underline'
              >
                {row.label}
              </a>
              <div className='text-muted-foreground flex items-center gap-2 text-xs'>
                <span>
                  {t('Current version')}: {row.current || '-'}
                </span>
                <span aria-hidden='true'>·</span>
                <span>
                  {acceptedLabel(row.accepted, isPrivileged, t)}
                </span>
                {upToDate ? (
                  <span className='text-primary'>{t('Up to date')}</span>
                ) : null}
              </div>
            </div>
          )
        })}
        <p className='text-muted-foreground text-xs'>
          {t('Accepted at')}: {formatTimestampToDate(settings.legal_accepted_at)}
        </p>
      </div>
    </TitledCard>
  )
}
