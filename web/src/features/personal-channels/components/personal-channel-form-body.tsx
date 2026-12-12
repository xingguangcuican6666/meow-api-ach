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

import { useCallback, useMemo } from 'react'
import { useFormContext, useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  sideDrawerFormClassName,
  sideDrawerSwitchItemClassName,
} from '@/components/drawer-layout'
import { JsonEditor } from '@/components/json-editor'
import { MultiSelect } from '@/components/multi-select'
import { PasswordInput } from '@/components/password-input'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ChannelConfiguration } from '@/features/channels/components/drawers/channel-configuration'
import {
  ChannelApiAccessSection,
  ChannelBasicSection,
  ChannelModelsSection,
} from '@/features/channels/components/drawers/sections'
import {
  FIELD_DESCRIPTIONS,
  FIELD_PLACEHOLDERS,
} from '@/features/channels/constants'
import {
  getChannelTypeLabel,
  getKeyPromptForType,
  parseModelsList,
} from '@/features/channels/lib'
import type { ChannelConfigurationSection } from '@/features/channels/lib/channel-configuration'

import { PERSONAL_CHANNEL_FIELD } from '../constants'
import {
  isFieldEditable,
  type PersonalChannelConfiguration,
  type PersonalChannelFormMode,
  type PersonalChannelFormValues,
} from '../lib'
import type { PersonalChannel, PersonalChannelMeta } from '../types'
import { PersonalChannelLockedField } from './personal-channel-locked-field'

type PersonalChannelFormBodyProps = {
  meta: PersonalChannelMeta | undefined
  mode: PersonalChannelFormMode
  channel: PersonalChannel | null
  section: ChannelConfigurationSection
  onSectionChange: (section: ChannelConfigurationSection) => void
  configuration: PersonalChannelConfiguration
  disabled: boolean
  onSubmit: ReturnType<UseFormReturn<PersonalChannelFormValues>['handleSubmit']>
}

export function PersonalChannelFormBody(props: PersonalChannelFormBodyProps) {
  const { t } = useTranslation()
  const form = useFormContext<PersonalChannelFormValues>()
  const { meta, mode, channel } = props
  const creating = mode === 'create'

  // The type only exists on the create form; an update keeps the stored value.
  const watchedType = useWatch({ control: form.control, name: 'type' })
  const currentTypeId = channel?.type ?? watchedType ?? 0

  const typeOptions = useMemo(() => {
    return (meta?.allowed_channel_types ?? []).map((item) => ({
      value: String(item.id),
      label: t(item.name, { defaultValue: item.name }),
      description: item.base_url,
    }))
  }, [meta, t])

  const currentTypeEntry = (meta?.allowed_channel_types ?? []).find(
    (item) => item.id === currentTypeId
  )

  // Operator presets are suggestions only: every field below still accepts a
  // typed value, so a preset list never narrows what the user may send.
  const baseUrlPresets =
    meta?.field_presets[PERSONAL_CHANNEL_FIELD.BASE_URL] ?? []
  const testModelPresets =
    meta?.field_presets[PERSONAL_CHANNEL_FIELD.TEST_MODEL] ?? []
  const systemPromptPresets =
    meta?.field_presets[PERSONAL_CHANNEL_FIELD.SYSTEM_PROMPT] ?? []

  const watchedModels = useWatch({ control: form.control, name: 'models' })
  const modelOptions = useMemo(() => {
    const selected = parseModelsList(watchedModels ?? '')
    const names = [...(meta?.model_presets ?? []), ...selected]
    return [...new Set(names)].map((name) => ({
      value: name,
      label: name,
    }))
  }, [meta, watchedModels])

  const nameEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME)
  const baseUrlEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.BASE_URL)
  const keyEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.KEY)
  const modelsEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODELS)
  const testModelEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.TEST_MODEL
  )
  const mappingEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.MODEL_MAPPING
  )
  const priorityEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.PRIORITY
  )
  const weightEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.WEIGHT)
  const paramOverrideEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.PARAM_OVERRIDE
  )
  const headerOverrideEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.HEADER_OVERRIDE
  )
  const forceFormatEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.FORCE_FORMAT
  )
  const thinkingEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.THINKING_TO_CONTENT
  )
  const systemPromptEditable = isFieldEditable(
    meta,
    PERSONAL_CHANNEL_FIELD.SYSTEM_PROMPT
  )
  const anySettingEditable =
    forceFormatEditable || thinkingEditable || systemPromptEditable

  const handleTypeChange = useCallback(
    (value: string | null) => {
      if (!value) return
      form.setValue('type', Number(value), {
        shouldDirty: true,
        shouldValidate: true,
      })
    },
    [form]
  )

  const connectionSection = (
    <ChannelBasicSection>
      <div className='grid gap-4'>
        {nameEditable ? (
          <FormField
            control={form.control}
            name='name'
            render={({ field }) => (
              <FormItem>
                <FormLabel required>{t('Name')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t(FIELD_PLACEHOLDERS.NAME)}
                    {...field}
                    value={field.value ?? ''}
                  />
                </FormControl>
                <FormDescription>
                  {t('Friendly name to identify this channel')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        ) : (
          <PersonalChannelLockedField
            label={t('Name')}
            value={channel?.name ?? t('Named after the provider type')}
          />
        )}

        {creating ? (
          <FormField
            control={form.control}
            name='type'
            render={({ field }) => (
              <FormItem>
                <FormLabel required>{t('Type')}</FormLabel>
                <FormControl>
                  <Combobox
                    id='personal-channel-type'
                    options={typeOptions}
                    value={String(field.value)}
                    onValueChange={handleTypeChange}
                    placeholder={t('Select a channel type')}
                    searchPlaceholder={t('Search channel types...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'The type is fixed after creation. Only types the administrator allows are listed.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        ) : (
          <PersonalChannelLockedField
            label={t('Type')}
            value={t(getChannelTypeLabel(currentTypeId), {
              defaultValue: getChannelTypeLabel(currentTypeId),
            })}
            hint={t('The type cannot be changed after creation')}
          />
        )}

        {baseUrlEditable && meta?.allow_custom_base_url ? (
          <FormField
            control={form.control}
            name='base_url'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Base URL')}</FormLabel>
                <FormControl>
                  <Combobox
                    options={baseUrlPresets.map((value) => ({
                      value,
                      label: value,
                    }))}
                    allowCustomValue
                    value={field.value ?? ''}
                    onValueChange={(value) => field.onChange(value ?? '')}
                    placeholder={
                      currentTypeEntry?.base_url ||
                      t('Leave empty to use default')
                    }
                    searchPlaceholder={t('Search or type an address...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(FIELD_DESCRIPTIONS.BASE_URL)}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        ) : (
          <PersonalChannelLockedField
            label={t('Base URL')}
            value={
              channel?.base_url ||
              currentTypeEntry?.base_url ||
              t('Provider default address')
            }
            hint={t(
              'Custom upstream addresses are disabled by the administrator'
            )}
          />
        )}
      </div>
    </ChannelBasicSection>
  )

  const modelsSection = (
    <ChannelModelsSection>
      {modelsEditable ? (
        <FormField
          control={form.control}
          name='models'
          render={({ field }) => (
            <FormItem>
              <FormLabel required>{t('Models')}</FormLabel>
              <FormControl>
                <MultiSelect
                  options={modelOptions}
                  selected={parseModelsList(field.value ?? '')}
                  onChange={(models) => field.onChange(models.join(','))}
                  placeholder={t(
                    'Select or add the models this channel serves'
                  )}
                  allowCreate
                  createLabel={t('Add "{{value}}"')}
                  emptyText={t('No matching models')}
                />
              </FormControl>
              <FormDescription>
                {meta && meta.max_models_per_channel > 0
                  ? t('Up to {{max}} models, comma separated', {
                      max: meta.max_models_per_channel,
                    })
                  : t('Models this channel may serve')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : (
        <PersonalChannelLockedField
          label={t('Models')}
          value={channel?.models}
          hint={t('The administrator decides which models are published')}
        />
      )}
    </ChannelModelsSection>
  )

  const apiAccessSection = (
    <ChannelApiAccessSection>
      {keyEditable ? (
        <FormField
          control={form.control}
          name='key'
          render={({ field }) => (
            <FormItem>
              <FormLabel required={creating}>{t('API Key')}</FormLabel>
              <FormControl>
                <PasswordInput
                  placeholder={
                    creating
                      ? t(getKeyPromptForType(currentTypeId))
                      : t('Leave empty to keep the current key')
                  }
                  autoComplete='new-password'
                  {...field}
                  value={field.value ?? ''}
                />
              </FormControl>
              <FormDescription>
                {creating
                  ? t(FIELD_DESCRIPTIONS.KEY)
                  : t(
                      'The stored key never leaves the server. Enter a new one to replace it.'
                    )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : (
        <PersonalChannelLockedField
          label={t('API Key')}
          value={
            channel?.key_set
              ? t('Credential on file')
              : t('No credential on file')
          }
          hint={t(
            'The administrator manages the credential; contact them to change it'
          )}
        />
      )}
    </ChannelApiAccessSection>
  )

  const mappingField = mappingEditable ? (
    <FormField
      control={form.control}
      name='model_mapping'
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t('Model Mapping')}</FormLabel>
          <FormControl>
            <JsonEditor
              value={field.value ?? ''}
              onChange={field.onChange}
              disabled={props.disabled}
              keyPlaceholder='request-model'
              valuePlaceholder='actual-model'
              keyLabel={t('Requested model')}
              valueLabel={t('Upstream model')}
              emptyMessage={t('No model mappings configured.')}
              template={{ 'request-model': 'actual-model' }}
            />
          </FormControl>
          <FormDescription>
            {t(FIELD_DESCRIPTIONS.MODEL_MAPPING)}
          </FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  ) : (
    <PersonalChannelLockedField
      label={t('Model Mapping')}
      value={channel?.model_mapping}
      hint={t('The administrator manages the model mapping')}
    />
  )

  const routingSection = (
    <div className='flex flex-col gap-5'>
      {mappingField}
      <div className='grid gap-4 sm:grid-cols-2'>
        {priorityEditable ? (
          <FormField
            control={form.control}
            name='priority'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Priority')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    placeholder='0'
                    {...field}
                    value={field.value ?? ''}
                    onChange={(event) =>
                      field.onChange(Number(event.target.value))
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(FIELD_DESCRIPTIONS.PRIORITY)}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        ) : (
          <PersonalChannelLockedField
            label={t('Priority')}
            value={String(channel?.priority ?? meta?.default_priority ?? 0)}
          />
        )}
        {weightEditable ? (
          <FormField
            control={form.control}
            name='weight'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Weight')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    placeholder='0'
                    {...field}
                    value={field.value ?? ''}
                    onChange={(event) =>
                      field.onChange(Number(event.target.value))
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(FIELD_DESCRIPTIONS.WEIGHT)}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        ) : (
          <PersonalChannelLockedField
            label={t('Weight')}
            value={String(channel?.weight ?? meta?.default_weight ?? 0)}
          />
        )}
      </div>
      {testModelEditable ? (
        <FormField
          control={form.control}
          name='test_model'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Test Model')}</FormLabel>
              <FormControl>
                <Combobox
                  options={testModelPresets.map((value) => ({
                    value,
                    label: value,
                  }))}
                  allowCustomValue
                  value={field.value ?? ''}
                  onValueChange={(value) => field.onChange(value ?? '')}
                  placeholder={t(FIELD_PLACEHOLDERS.TEST_MODEL)}
                  searchPlaceholder={t('Search or type a model...')}
                />
              </FormControl>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.TEST_MODEL)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : (
        <PersonalChannelLockedField
          label={t('Test Model')}
          value={channel?.test_model || meta?.default_test_model}
        />
      )}
    </div>
  )

  const requestSection = (
    <div className='flex flex-col gap-5'>
      {paramOverrideEditable ? (
        <FormField
          control={form.control}
          name='param_override'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Parameter Override')}</FormLabel>
              <FormControl>
                <JsonEditor
                  value={field.value ?? ''}
                  onChange={field.onChange}
                  disabled={props.disabled}
                  keyPlaceholder={t('Parameter')}
                  valuePlaceholder={t('Value')}
                  keyLabel={t('Parameter')}
                  valueLabel={t('Value')}
                  emptyMessage={t('No parameter overrides configured.')}
                  template={{ temperature: 0.7 }}
                  valueType='any'
                />
              </FormControl>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.PARAM_OVERRIDE)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : (
        <PersonalChannelLockedField
          label={t('Parameter Override')}
          value={channel?.param_override}
        />
      )}
      {headerOverrideEditable ? (
        <FormField
          control={form.control}
          name='header_override'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Header Override')}</FormLabel>
              <FormControl>
                <JsonEditor
                  value={field.value ?? ''}
                  onChange={field.onChange}
                  disabled={props.disabled}
                  keyPlaceholder='X-Custom-Header'
                  valuePlaceholder={t('Value')}
                  keyLabel={t('Header')}
                  valueLabel={t('Value')}
                  emptyMessage={t('No header overrides configured.')}
                  template={{ 'X-Custom-Header': 'value' }}
                />
              </FormControl>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.HEADER_OVERRIDE)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : (
        <PersonalChannelLockedField
          label={t('Header Override')}
          value={channel?.header_override}
        />
      )}
    </div>
  )

  const otherSection = anySettingEditable ? (
    <div className='flex flex-col gap-4'>
      {forceFormatEditable && (
        <FormField
          control={form.control}
          name='force_format'
          render={({ field }) => (
            <FormItem className={sideDrawerSwitchItemClassName()}>
              <div className='flex flex-col gap-0.5 pr-4'>
                <FormLabel>{t('Force Format')}</FormLabel>
                <FormDescription className='text-xs'>
                  {t(
                    'Force format response to OpenAI standard (OpenAI channel only)'
                  )}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value === true}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />
      )}
      {thinkingEditable && (
        <FormField
          control={form.control}
          name='thinking_to_content'
          render={({ field }) => (
            <FormItem className={sideDrawerSwitchItemClassName()}>
              <div className='flex flex-col gap-0.5 pr-4'>
                <FormLabel>{t('Thinking to Content')}</FormLabel>
                <FormDescription className='text-xs'>
                  {t('Convert reasoning_content to  thinking tag in content')}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value === true}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />
      )}
      {systemPromptEditable && (
        <FormField
          control={form.control}
          name='system_prompt'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('System Prompt')}</FormLabel>
              <FormControl>
                <Textarea
                  placeholder={t(
                    'Enter system prompt (user prompt takes priority)'
                  )}
                  rows={3}
                  {...field}
                  value={field.value ?? ''}
                />
              </FormControl>
              <FormDescription>
                {t('Default system prompt for this channel')}
              </FormDescription>
              {systemPromptPresets.length > 0 && (
                <div className='flex flex-wrap gap-1.5'>
                  {systemPromptPresets.map((preset) => (
                    <Button
                      key={preset}
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={() => field.onChange(preset)}
                    >
                      {preset}
                    </Button>
                  ))}
                </div>
              )}
              <FormMessage />
            </FormItem>
          )}
        />
      )}
    </div>
  ) : (
    <PersonalChannelLockedField
      label={t('Request & Response')}
      value={t('The administrator keeps these settings')}
    />
  )

  return (
    <form
      id='personal-channel-form'
      onSubmit={props.onSubmit}
      className={sideDrawerFormClassName('gap-5')}
    >
      <ChannelConfiguration
        section={props.section}
        onSectionChange={props.onSectionChange}
        statuses={props.configuration.statuses}
        badges={props.configuration.badges}
        connection={
          <div className='flex flex-col gap-5'>
            {connectionSection}
            {apiAccessSection}
          </div>
        }
        models={modelsSection}
        quickOptions={null}
        routing={routingSection}
        request={requestSection}
        other={otherSection}
      />
    </form>
  )
}
