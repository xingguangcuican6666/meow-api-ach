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

import { useMutation } from '@tanstack/react-query'
import { useEffect, useRef, useMemo, type ReactNode } from 'react'
import { useFormContext, useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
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
  ChannelAuthSection,
  ChannelBasicSection,
  ChannelModelsSection,
} from '@/features/channels/components/drawers/sections'
import { ModelMappingEditor } from '@/features/channels/components/model-mapping-editor'
import { UpstreamModelSelection } from '@/features/channels/components/upstream-model-selection'
import {
  FIELD_DESCRIPTIONS,
  FIELD_PLACEHOLDERS,
} from '@/features/channels/constants'
import { getKeyPromptForType, parseModelsList } from '@/features/channels/lib'
import type { ChannelConfigurationSection } from '@/features/channels/lib/channel-configuration'
import { requireServerSuccess } from '@/lib/server-error-message'

import { fetchPersonalModels } from '../api'
import {
  type PersonalChannelField,
  personalOptions,
  fieldChoices,
  PERSONAL_CHANNEL_FIELD,
} from '../constants'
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

function displayOption(
  value: string,
  kind: string,
  t: ReturnType<typeof useTranslation>['t']
): string {
  if (kind === 'bool' || kind === 'boolean') {
    return value === 'true' ? t('Enabled') : t('Disabled')
  }
  return value || '—'
}

export function PersonalChannelFormBody(props: PersonalChannelFormBodyProps) {
  const { t } = useTranslation()
  const form = useFormContext<PersonalChannelFormValues>()
  const { meta, mode, channel } = props
  const creating = mode === 'create'

  // The type only exists on the create form; an update keeps the stored value.
  const watchedType = useWatch({ control: form.control, name: 'type' })
  const currentTypeId = channel?.type ?? watchedType ?? 0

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
  const discovery = useMutation({
    gcTime: 0,
    mutationFn: async () => {
      const key = form.getValues('key')?.trim()
      if (!key) {
        if (!channel) throw new Error(t('An upstream API key is required'))
        return (
          requireServerSuccess(await fetchPersonalModels({ id: channel.id }))
            .data ?? []
        )
      }
      const connection = {
        key,
        type: currentTypeId,
        base_url: form.getValues('base_url') ?? '',
      }
      const result = requireServerSuccess(await fetchPersonalModels(connection))
      return result.data ?? []
    },
    onSuccess: (models) => {
      if (!models.length) toast.info(t('No models fetched from upstream'))
    },
  })
  // Check saved connections once when the owner opens the editor. Results
  // stay in the draft until Save and never enter the global model scanner.
  const checkedChannel = useRef<number | null>(null)
  const checkUpdates = useWatch({
    control: form.control,
    name: 'options.upstream_model_update_check_enabled',
  })
  const { mutate: discover } = discovery
  useEffect(() => {
    if (
      !channel ||
      checkedChannel.current === channel.id ||
      checkUpdates !== 'true' ||
      !isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODELS)
    ) {
      return
    }
    checkedChannel.current = channel.id
    discover(undefined, {
      onSuccess: (models) => {
        const options = form.getValues('options')
        if (
          options?.upstream_model_update_auto_sync_enabled !== 'true' ||
          form.getFieldState('models').isDirty
        ) {
          return
        }
        const ignored = new Set(
          parseModelsList(options.upstream_model_update_ignored_models ?? '')
        )
        const next = [
          ...new Set([
            ...parseModelsList(form.getValues('models') ?? ''),
            ...models.filter((name) => !ignored.has(name)),
          ]),
        ]
        form.setValue(
          'models',
          next.slice(0, meta?.max_models_per_channel || next.length).join(','),
          { shouldDirty: true, shouldValidate: true }
        )
      },
    })
  }, [channel, checkUpdates, discover, form, meta])
  const modelOptions = useMemo(() => {
    const selected = parseModelsList(watchedModels ?? '')
    const rule = meta?.field_rules?.models
    const names =
      rule?.mode === 'choices'
        ? rule.values
        : [
            ...(meta?.model_presets ?? []),
            ...(discovery.data ?? []),
            ...selected,
          ]
    return [...new Set(names)].map((name) => ({
      value: name,
      label: name,
    }))
  }, [meta, watchedModels, discovery.data])

  const nameEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME)
  const baseUrlEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.BASE_URL)
  const keyEditable =
    creating || isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.KEY)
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

  const rules = meta?.field_rules
  const sections: Record<string, ReactNode[]> = {
    connection: [],

    routing: [],
    request: [],
    other: [],
  }
  for (const [name, option] of Object.entries(personalOptions)) {
    const rule = rules?.[name]
    if (!rule || option.area === 'quick') continue
    let title = t(option.label)
    if (name === 'other') {
      const typeLabels: Record<number, string> = {
        3: t('Default API Version'),
        18: t('Model Version'),
        21: t('Knowledge Base ID'),
        39: t('Account ID'),
        41: t('Deployment Region'),
      }
      title = typeLabels[currentTypeId] ?? title
    }
    const choices =
      rule.mode === 'choices' ? rule.values : fieldChoices[option.kind]
    sections[option.area].push(
      <FormField
        key={name}
        control={form.control}
        name={`options.${name}`}
        render={({ field }) => {
          const value = field.value ?? ''
          if (rule.mode === 'fixed') {
            return (
              <PersonalChannelLockedField
                label={title}
                value={displayOption(rule.values[0], option.kind, t)}
              />
            )
          }
          let input: ReactNode
          if (option.kind === 'bool' && rule.mode === 'free') {
            input = (
              <Switch
                checked={value === 'true'}
                onCheckedChange={(checked) => field.onChange(String(checked))}
              />
            )
          } else if (choices) {
            input = (
              <Combobox
                aria-label={title}
                options={choices.map((item) => ({
                  value: item,
                  label: displayOption(item, option.kind, t),
                }))}
                value={value}
                onValueChange={field.onChange}
              />
            )
          } else if (option.kind === 'json') {
            input = (
              <JsonEditor
                value={value}
                onChange={field.onChange}
                keyLabel={t('Status Code')}
                valueLabel={t('Status Code')}
              />
            )
          } else if (name.endsWith('keywords') || name === 'remark') {
            input = <Textarea {...field} value={value} />
          } else {
            input = <Input {...field} value={value} />
          }
          return (
            <FormItem
              className={
                option.kind === 'bool' && rule.mode === 'free'
                  ? sideDrawerSwitchItemClassName()
                  : undefined
              }
            >
              <FormLabel>{title}</FormLabel>
              <FormControl>{input}</FormControl>
              <FormMessage />
            </FormItem>
          )
        }}
      />
    )
  }
  function policyField(
    name: PersonalChannelField,
    label: string,
    original: ReactNode
  ): ReactNode {
    const rule = rules?.[name]
    if (!rule || rule.mode === 'free') return original
    const kind = typeof form.getValues(name)
    if (rule.mode === 'fixed') {
      return (
        <PersonalChannelLockedField
          label={label}
          value={displayOption(rule.values[0], kind, t)}
        />
      )
    }
    if (name === 'models') return original
    return (
      <FormField
        control={form.control}
        name={name}
        render={({ field }) => (
          <FormItem>
            <FormLabel>{label}</FormLabel>
            <FormControl>
              <Combobox
                aria-label={label}
                options={rule.values.map((value) => ({
                  value,
                  label: displayOption(value, kind, t),
                }))}
                value={String(field.value ?? '')}
                onValueChange={(value) => {
                  if (value === null) return
                  if (kind === 'number') field.onChange(Number(value))
                  else if (kind === 'boolean') field.onChange(value === 'true')
                  else field.onChange(value)
                }}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    )
  }

  const connectionSection = (
    <ChannelBasicSection>
      <div className='grid gap-4'>
        {policyField(
          'name',
          t('Name'),
          nameEditable ? (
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
          )
        )}

        {sections.connection}
      </div>
    </ChannelBasicSection>
  )

  const modelsSection = (
    <ChannelModelsSection modelsOnly>
      <div className='border-border/60 bg-muted/10 grid gap-4 rounded-lg border p-4'>
        {policyField(
          'models',
          t('Models'),
          modelsEditable ? (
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
                      allowCreate={
                        meta?.field_rules?.models?.mode !== 'choices'
                      }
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
          )
        )}
        {modelsEditable && (
          <div className='grid gap-2 border-t pt-4'>
            <p className='text-sm font-medium'>{t('Quick actions')}</p>
            <div className='flex flex-wrap gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={props.disabled || discovery.isPending}
                onClick={() => discovery.mutate()}
              >
                {discovery.isPending
                  ? t('Fetching models...')
                  : t('Fetch from Upstream')}
              </Button>
              {modelOptions.length > 0 && (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => {
                    const names = [
                      ...new Set([
                        ...parseModelsList(watchedModels ?? ''),
                        ...modelOptions.map((item) => item.value),
                      ]),
                    ]
                    form.setValue(
                      'models',
                      names
                        .slice(0, meta?.max_models_per_channel || names.length)
                        .join(','),
                      { shouldDirty: true, shouldValidate: true }
                    )
                  }}
                >
                  {t('Fill Related Models')}
                </Button>
              )}
              <CopyButton
                value={watchedModels ?? ''}
                variant='outline'
                size='sm'
              >
                {t('Copy all models')}
              </CopyButton>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                onClick={() =>
                  form.setValue('models', '', {
                    shouldDirty: true,
                    shouldValidate: true,
                  })
                }
              >
                {t('Clear all')}
              </Button>
            </div>
            {discovery.data?.length ? (
              <UpstreamModelSelection
                models={discovery.data}
                existingModels={parseModelsList(channel?.models ?? '')}
                selected={parseModelsList(watchedModels ?? '')}
                showChanges={!creating}
                onChange={(names) =>
                  form.setValue('models', names.join(','), {
                    shouldDirty: true,
                    shouldValidate: true,
                  })
                }
              />
            ) : null}
          </div>
        )}
      </div>
    </ChannelModelsSection>
  )

  const apiAccessSection = (
    <ChannelApiAccessSection>
      <div className='border-border/60 bg-muted/10 grid gap-4 rounded-lg border p-4'>
        {policyField(
          'base_url',
          t('Base URL'),
          baseUrlEditable && meta?.allow_custom_base_url ? (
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
          )
        )}
        <ChannelAuthSection>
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
        </ChannelAuthSection>
      </div>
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
            <ModelMappingEditor
              value={field.value ?? ''}
              onChange={field.onChange}
              disabled={props.disabled}
              sourceModelOptions={parseModelsList(watchedModels ?? '')}
              targetModelOptions={modelOptions.map((item) => item.value)}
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
      {policyField('model_mapping', t('Model Mapping'), mappingField)}
      {sections.routing}
      <div className='grid gap-4 sm:grid-cols-2'>
        {policyField(
          'priority',
          t('Priority'),
          priorityEditable ? (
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
          )
        )}
        {policyField(
          'weight',
          t('Weight'),
          weightEditable ? (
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
          )
        )}
      </div>
      {policyField(
        'test_model',
        t('Test Model'),
        testModelEditable ? (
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
        )
      )}
    </div>
  )

  const requestSection = (
    <div className='flex flex-col gap-5'>
      {sections.request}
      {policyField(
        'param_override',
        t('Parameter Override'),
        paramOverrideEditable ? (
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
        )
      )}
      {policyField(
        'header_override',
        t('Header Override'),
        headerOverrideEditable ? (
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
        )
      )}
    </div>
  )

  const otherSection = (
    <div className='flex flex-col gap-4'>
      {!sections.other.length &&
        !forceFormatEditable &&
        !thinkingEditable &&
        !systemPromptEditable &&
        !rules?.force_format &&
        !rules?.thinking_to_content &&
        !rules?.system_prompt && (
          <PersonalChannelLockedField
            label={t('Other Settings')}
            value={t('The administrator keeps these settings')}
          />
        )}
      {sections.other}
      {policyField(
        'force_format',
        t('Force Format'),
        forceFormatEditable && (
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
        )
      )}
      {policyField(
        'thinking_to_content',
        t('Thinking to Content'),
        thinkingEditable && (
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
        )
      )}
      {policyField(
        'system_prompt',
        t('System Prompt'),
        systemPromptEditable && (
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
        )
      )}
    </div>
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
