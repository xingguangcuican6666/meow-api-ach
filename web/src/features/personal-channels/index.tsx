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

import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useAuthStore } from '@/stores/auth-store'

import { PersonalChannelsDialogs } from './components/personal-channels-dialogs'
import { PersonalChannelsList } from './components/personal-channels-list'
import { PersonalChannelsPrimaryButtons } from './components/personal-channels-primary-buttons'
import { PersonalChannelsProvider } from './components/personal-channels-provider'
import { ERROR_MESSAGES } from './constants'
import { usePersonalChannelMeta } from './hooks/use-personal-channel-meta'

function PersonalChannelsBody() {
  const { t } = useTranslation()
  const { enabled, isLoading, isError, refetch } = usePersonalChannelMeta()

  if (isLoading) {
    return null
  }

  if (isError) {
    return (
      <div
        role='alert'
        className='flex flex-col items-center justify-center gap-3 py-12'
      >
        <span className='text-destructive text-sm'>
          {t(ERROR_MESSAGES.META_FAILED)}
        </span>
        <Button type='button' variant='outline' onClick={() => void refetch()}>
          {t('Retry')}
        </Button>
      </div>
    )
  }

  return (
    <div className='flex flex-col gap-4'>
      {!enabled && (
        <Alert>
          <AlertDescription>
            {t(
              'Personal channels are switched off. Existing channels stay usable through their tokens, but creating and editing are disabled.'
            )}
          </AlertDescription>
        </Alert>
      )}
      <PersonalChannelsList />
    </div>
  )
}

export function PersonalChannels() {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const { t } = useTranslation()

  return (
    <PersonalChannelsProvider key={userId}>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>
          {t('Personal Channels')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <PersonalChannelsPrimaryButtons />
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <PersonalChannelsBody />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <PersonalChannelsDialogs />
    </PersonalChannelsProvider>
  )
}
