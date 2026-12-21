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
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { logout } from '@/features/auth/api'
import { useStatus } from '@/hooks/use-status'
import { getSelf } from '@/lib/api'
import { clearAuthenticatedClientState } from '@/lib/auth-session'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'

import { acceptLegalDocuments } from '../api'

/** Same order of magnitude as the backend's content hash: 12 hex chars. */
function shortVersion(version?: string): string {
  return version ? version.slice(0, 12) : ''
}

function safeParse(value: string): Record<string, unknown> {
  try {
    return JSON.parse(value) as Record<string, unknown>
  } catch {
    return {}
  }
}

/**
 * Asks a common user to accept the legal documents published right now.
 *
 * Rendered from both console frames. It never shows for administrators or the
 * root user, and the backend applies the same rule: their keys are never
 * blocked. The dialog cannot be dismissed — the user either accepts or signs
 * out — because the server refuses API access until consent is recorded.
 */
export function LegalConsentDialog() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { status } = useStatus()
  const auth = useAuthStore((state) => state.auth)
  const user = auth.user
  const [checked, setChecked] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [signingOut, setSigningOut] = useState(false)

  const isPrivileged = !!user && user.role >= 10
  const versions = status?.legal_versions
  // Without the version snapshot (e.g. a stale cached status) we cannot tell
  // whether consent is owed, so the dialog stays closed until it loads.
  const agreementEnabled = Boolean(versions?.agreement.enabled)
  const privacyEnabled = Boolean(versions?.privacy.enabled)

  const setting =
    typeof user?.setting === 'string' ? safeParse(user.setting) : user?.setting
  const acceptedAgreement = String(setting?.legal_agreement_version ?? '')
  const acceptedPrivacy = String(setting?.legal_privacy_version ?? '')

  const missingAgreement =
    agreementEnabled &&
    Boolean(versions?.agreement.version) &&
    acceptedAgreement !== versions?.agreement.version
  const missingPrivacy =
    privacyEnabled &&
    Boolean(versions?.privacy.version) &&
    acceptedPrivacy !== versions?.privacy.version

  // The dialog is always closed for privileged users and for guests.
  const open =
    !!user &&
    !!versions &&
    !isPrivileged &&
    (missingAgreement || missingPrivacy)

  useEffect(() => {
    if (!open) setChecked(false)
  }, [open])

  if (!open) return null

  const refreshSelf = async () => {
    const response = await getSelf()
    if (response.success && response.data) {
      auth.setUser(response.data as AuthUser)
    }
  }

  const handleAccept = async () => {
    setSubmitting(true)
    try {
      requireServerSuccess(await acceptLegalDocuments())
      await refreshSelf()
      await queryClient.invalidateQueries({ queryKey: ['status'] })
      toast.success(t('Thanks for accepting the legal terms'))
    } catch (error) {
      handleServerError(error, t('Failed to record your consent'))
    } finally {
      setSubmitting(false)
    }
  }

  const handleSignOut = async () => {
    setSigningOut(true)
    try {
      const response = await logout()
      if (!response.success) {
        handleServerError(response, t('Failed to sign out session'))
        return
      }
      clearAuthenticatedClientState(queryClient)
      toast.success(t('Signed out'))
      void navigate({ to: '/sign-in', replace: true })
    } catch (error) {
      handleServerError(error, t('Failed to sign out session'))
    } finally {
      setSigningOut(false)
    }
  }

  const publishTime = versions?.publish_time
  const versionSummary = [
    missingAgreement && versions?.agreement.version
      ? `${t('User Agreement')}: ${shortVersion(versions.agreement.version)}`
      : '',
    missingPrivacy && versions?.privacy.version
      ? `${t('Privacy Policy')}: ${shortVersion(versions.privacy.version)}`
      : '',
  ]
    .filter(Boolean)
    .join(' · ')

  return (
    <Dialog
      open
      // The terms gate API access server-side, so there is no dismiss path
      // other than accepting or signing out.
      onOpenChange={() => undefined}
      title={t('Updated legal terms')}
      description={t(
        'The user agreement or privacy policy has changed. Please read and accept the latest version to continue.'
      )}
      contentHeight='auto'
      showCloseButton={false}
      initialFocus={false}
      footer={
        <>
          <Button
            variant='outline'
            disabled={submitting || signingOut}
            onClick={handleSignOut}
          >
            {signingOut ? t('Signing out...') : t('Sign out')}
          </Button>
          <Button
            disabled={!checked || submitting || signingOut}
            onClick={handleAccept}
          >
            {submitting ? t('Processing...') : t('Accept and continue')}
          </Button>
        </>
      }
    >
      <div className='flex flex-col gap-4'>
        {versionSummary ? (
          <p className='text-muted-foreground text-xs'>
            {t('Effective version')}: {versionSummary}
            {publishTime
              ? ` · ${t('Published at')} ${formatTimestampToDate(publishTime)}`
              : ''}
          </p>
        ) : null}

        <div className='border-border/60 bg-muted/40 flex items-start gap-3 rounded-md border p-3'>
          <Checkbox
            id='legal-consent-dialog'
            checked={checked}
            onCheckedChange={(value) => setChecked(value === true)}
            className='mt-0.5'
          />
          <Label
            htmlFor='legal-consent-dialog'
            className='text-muted-foreground items-start gap-1 text-left text-xs leading-5 font-normal'
          >
            <span>
              {t('I have read and agree to the')}{' '}
              {agreementEnabled && (
                <a
                  href='/user-agreement'
                  target='_blank'
                  rel='noopener noreferrer'
                  className='text-primary hover:underline'
                >
                  {t('User Agreement')}
                </a>
              )}
              {agreementEnabled && privacyEnabled && ' and the '}
              {privacyEnabled && (
                <a
                  href='/privacy-policy'
                  target='_blank'
                  rel='noopener noreferrer'
                  className='text-primary hover:underline'
                >
                  {t('Privacy Policy')}
                </a>
              )}
              .
            </span>
          </Label>
        </div>

        <p className='text-muted-foreground text-xs'>
          {t(
            'API access is paused until you accept. Your keys resume automatically afterwards.'
          )}
        </p>
      </div>
    </Dialog>
  )
}
