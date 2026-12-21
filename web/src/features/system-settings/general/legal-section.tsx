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
import type { Resolver } from 'react-hook-form'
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
import { Textarea } from '@/components/ui/textarea'
import { useStatus } from '@/hooks/use-status'
import { formatTimestampToDate } from '@/lib/format'

import { FormDirtyIndicator } from '../components/form-dirty-indicator'
import { FormNavigationGuard } from '../components/form-navigation-guard'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsFormGridItem,
  SettingsSwitchField,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'

const legalSchema = z.object({
  legal: z.object({
    agreement_template_enabled: z.boolean(),
    privacy_policy_template_enabled: z.boolean(),
    entity_name: z.string().optional(),
    contact_email: z.string().email().optional().or(z.literal('')),
    user_agreement: z.string().optional(),
    privacy_policy: z.string().optional(),
  }),
})

type LegalFormValues = z.infer<typeof legalSchema>

type LegalSectionProps = {
  defaultValues: {
    legal?: Partial<LegalFormValues['legal']>
  }
}

function normalizeText(value: unknown): string {
  if (value === undefined || value === null) return ''
  return typeof value === 'string' ? value : String(value)
}

export function LegalSection({ defaultValues }: LegalSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const { status } = useStatus()
  const versions = status?.legal_versions
  const publishedVersions = [
    versions?.agreement.enabled && versions.agreement.version
      ? `${t('User Agreement')} ${versions.agreement.version.slice(0, 12)}`
      : '',
    versions?.privacy.enabled && versions.privacy.version
      ? `${t('Privacy Policy')} ${versions.privacy.version.slice(0, 12)}`
      : '',
  ].filter(Boolean)

  const normalizedDefaults: LegalFormValues = {
    legal: {
      agreement_template_enabled:
        defaultValues.legal?.agreement_template_enabled ?? false,
      privacy_policy_template_enabled:
        defaultValues.legal?.privacy_policy_template_enabled ?? false,
      entity_name: normalizeText(defaultValues.legal?.entity_name),
      contact_email: normalizeText(defaultValues.legal?.contact_email),
      user_agreement: normalizeText(defaultValues.legal?.user_agreement),
      privacy_policy: normalizeText(defaultValues.legal?.privacy_policy),
    },
  }

  const schemaWithI18n = z.object({
    legal: z.object({
      agreement_template_enabled: z.boolean(),
      privacy_policy_template_enabled: z.boolean(),
      entity_name: z.string().optional(),
      contact_email: z
        .string()
        .refine(
          (value) => value === '' || z.string().email().safeParse(value).success,
          {
            error: () => t('Enter a valid email address'),
          }
        )
        .optional(),
      user_agreement: z.string().optional(),
      privacy_policy: z.string().optional(),
    }),
  })

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<LegalFormValues>({
      resolver: zodResolver(schemaWithI18n) as Resolver<
        LegalFormValues,
        unknown,
        LegalFormValues
      >,
      defaultValues: normalizedDefaults,
      onSubmit: async (_data, changedFields) => {
        for (const [key, value] of Object.entries(changedFields)) {
          await updateOption.mutateAsync({
            key,
            value: typeof value === 'boolean' ? value : normalizeText(value),
          })
        }
      },
    })

  return (
    <>
      <FormNavigationGuard when={isDirty} />

      <SettingsSection title={t('Legal Documents')}>
        <Form {...form}>
          <SettingsForm onSubmit={handleSubmit}>
            <SettingsPageFormActions
              onSave={handleSubmit}
              onReset={handleReset}
              isSaving={isSubmitting || updateOption.isPending}
              isResetDisabled={!isDirty}
            />
            <FormDirtyIndicator isDirty={isDirty} />
            <SettingsFormGrid>
              <SettingsFormGridItem span='full'>
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'Enable a template to publish a standard agreement or policy. Enter the entity name to fill in the template; your own content is shown as well.'
                  )}
                </p>
              </SettingsFormGridItem>

              <SettingsFormGridItem span='full'>
                <div className='bg-muted/40 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md border p-3 text-xs'>
                  <span className='font-medium'>
                    {t('Current published version')}
                  </span>
                  <span className='text-muted-foreground'>
                    {publishedVersions.length > 0
                      ? publishedVersions.join(' · ')
                      : t('No document published yet')}
                  </span>
                  {versions?.publish_time ? (
                    <span className='text-muted-foreground'>
                      {t('Published at')}:{' '}
                      {formatTimestampToDate(versions.publish_time)}
                    </span>
                  ) : null}
                </div>
                <p className='text-muted-foreground mt-1 text-xs'>
                  {t(
                    'Saving any legal document publishes the current content. Users accept the new version the next time they sign in.'
                  )}
                </p>
              </SettingsFormGridItem>

              <FormField
                control={form.control}
                name='legal.agreement_template_enabled'
                render={({ field }) => (
                  <SettingsSwitchField
                    controlId='legal.agreement_template_enabled'
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    label={t('Use user agreement template')}
                    description={t(
                      'Publish the template along with the content below, even when the content is empty.'
                    )}
                  />
                )}
              />

              <FormField
                control={form.control}
                name='legal.privacy_policy_template_enabled'
                render={({ field }) => (
                  <SettingsSwitchField
                    controlId='legal.privacy_policy_template_enabled'
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    label={t('Use privacy policy template')}
                    description={t(
                      'Publish the template along with the content below, even when the content is empty.'
                    )}
                  />
                )}
              />

              <FormField
                control={form.control}
                name='legal.entity_name'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Legal entity')}</FormLabel>
                    <FormControl>
                      <Input placeholder='MeowArch Inc.' {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'The company or person operating the service, shown in the templates.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='legal.contact_email'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Contact email')}</FormLabel>
                    <FormControl>
                      <Input placeholder='support@example.com' {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Where users can reach you about the agreement and privacy policy.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='legal.user_agreement'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('User Agreement')}</FormLabel>
                    <FormControl>
                      <Textarea
                        placeholder={t(
                          'Provide Markdown, HTML, or an external URL for the user agreement'
                        )}
                        rows={6}
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Supports Markdown, HTML, or a full URL to redirect users. When the template is enabled, this content is shown before the template.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='legal.privacy_policy'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Privacy Policy')}</FormLabel>
                    <FormControl>
                      <Textarea
                        placeholder={t(
                          'Provide Markdown, HTML, or an external URL for the privacy policy'
                        )}
                        rows={6}
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Supports Markdown, HTML, or a full URL to redirect users. When the template is enabled, this content is shown before the template.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsFormGrid>
          </SettingsForm>
        </Form>
      </SettingsSection>
    </>
  )
}
