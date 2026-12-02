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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

// A nested form model keeps the dotted option keys aligned with
// react-hook-form's path semantics; flat keys with dots make form state
// silently diverge from what zod validates on submit.
const oauthServerSchema = z.object({
  oauth_server: z.object({
    enabled: z.boolean(),
    issuer: z.string(),
    access_token_ttl: z.number().int().min(0),
    refresh_token_ttl: z.number().int().min(0),
    authorization_code_ttl: z.number().int().min(0),
    allow_user_registration: z.boolean(),
  }),
})

type OAuthServerFormInput = z.input<typeof oauthServerSchema>
type OAuthServerFormValues = z.output<typeof oauthServerSchema>

export type OAuthServerSettings = {
  'oauth_server.enabled': boolean
  'oauth_server.issuer': string
  'oauth_server.access_token_ttl': number
  'oauth_server.refresh_token_ttl': number
  'oauth_server.authorization_code_ttl': number
  'oauth_server.allow_user_registration': boolean
}

const buildFormDefaults = (
  defaults: OAuthServerSettings
): OAuthServerFormInput => ({
  oauth_server: {
    enabled: defaults['oauth_server.enabled'],
    issuer: defaults['oauth_server.issuer'] ?? '',
    access_token_ttl: defaults['oauth_server.access_token_ttl'],
    refresh_token_ttl: defaults['oauth_server.refresh_token_ttl'],
    authorization_code_ttl: defaults['oauth_server.authorization_code_ttl'],
    allow_user_registration: defaults['oauth_server.allow_user_registration'],
  },
})

const normalizeFormValues = (
  values: OAuthServerFormValues
): OAuthServerSettings => ({
  'oauth_server.enabled': values.oauth_server.enabled,
  'oauth_server.issuer': values.oauth_server.issuer,
  'oauth_server.access_token_ttl': values.oauth_server.access_token_ttl,
  'oauth_server.refresh_token_ttl': values.oauth_server.refresh_token_ttl,
  'oauth_server.authorization_code_ttl':
    values.oauth_server.authorization_code_ttl,
  'oauth_server.allow_user_registration':
    values.oauth_server.allow_user_registration,
})

const ttlFields = [
  {
    name: 'access_token_ttl',
    label: 'Access token lifetime (seconds)',
    description: 'Defaults to 86400 when zero.',
  },
  {
    name: 'refresh_token_ttl',
    label: 'Refresh token lifetime (seconds)',
    description: 'Defaults to 2592000 when zero.',
  },
  {
    name: 'authorization_code_ttl',
    label: 'Authorization code lifetime (seconds)',
    description: 'Defaults to 600 when zero.',
  },
] as const

type OAuthServerSectionProps = {
  defaultValues: OAuthServerSettings
  signingKeyId: string
}

export function OAuthServerSection(props: OAuthServerSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const formDefaults = useMemo(
    () => buildFormDefaults(props.defaultValues),
    [props.defaultValues]
  )
  const form = useForm<OAuthServerFormInput, unknown, OAuthServerFormValues>({
    resolver: zodResolver(oauthServerSchema),
    mode: 'onChange',
    defaultValues: formDefaults,
  })

  const onSubmit = async (values: OAuthServerFormValues) => {
    const normalized = normalizeFormValues(values)
    for (const key of Object.keys(
      normalized
    ) as (keyof OAuthServerSettings)[]) {
      if (normalized[key] !== props.defaultValues[key]) {
        await updateOption.mutateAsync({ key, value: normalized[key] })
      }
    }
  }

  return (
    <SettingsSection title={t('OAuth Server')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save OAuth server settings'
          />
          <FormField
            control={form.control}
            name='oauth_server.enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable OAuth Server')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Let this instance act as an OAuth 2.0 / OpenID Connect identity provider for third-party applications.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
          <FormField
            control={form.control}
            name='oauth_server.issuer'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Issuer')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('Defaults to the server address')}
                    autoComplete='off'
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'OIDC issuer identifier. Leave empty to derive it from the server address.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {ttlFields.map((item) => (
            <FormField
              key={item.name}
              control={form.control}
              name={`oauth_server.${item.name}`}
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t(item.label)}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      step={1}
                      value={field.value}
                      onBlur={field.onBlur}
                      onChange={(event) =>
                        field.onChange(
                          Number.parseInt(event.target.value, 10) || 0
                        )
                      }
                    />
                  </FormControl>
                  <FormDescription>{t(item.description)}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          ))}
          <FormField
            control={form.control}
            name='oauth_server.allow_user_registration'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Allow users to register applications')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'When enabled, every signed-in user may create OAuth applications in addition to users granted the per-user permission.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
          <FormItem>
            <FormLabel>{t('Signing key ID')}</FormLabel>
            <FormControl>
              <Input
                readOnly
                value={props.signingKeyId}
                placeholder={t('Generated automatically on first use')}
              />
            </FormControl>
            <FormDescription>
              {t(
                'The private signing key never leaves the server; only its key ID is shown here.'
              )}
            </FormDescription>
          </FormItem>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
