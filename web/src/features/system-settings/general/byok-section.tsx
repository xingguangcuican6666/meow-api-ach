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
import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useRef } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { MultiSelect } from '@/components/multi-select'
import { TagInput } from '@/components/tag-input'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Combobox } from '@/components/ui/combobox'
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
import { Tabs, TabsList, TabsContent, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import {
  PERSONAL_CHANNEL_META_QUERY_KEY,
  fieldChoices,
  personalOptions,
  PERSONAL_CHANNEL_FIELD,
} from '@/features/personal-channels/constants'
import { personalFieldRulesSchema } from '@/features/personal-channels/types'

import {
  SettingsForm,
  SettingsFormGrid,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { safeNumberFieldProps } from '../utils/numeric-field'

/**
 * react-hook-form reads dotted names as nested paths, so the form is modelled
 * as a nested `byok_setting` object and flattened back to `byok_setting.*`
 * on save. Array options are submitted as JSON strings, matching how the
 * server serializes slices in the config framework.
 */
const byokSchema = z.object({
  byok_setting: z.object({
    field_rules: personalFieldRulesSchema,
    enabled: z.boolean(),
    allow_custom_base_url: z.boolean(),
    allowed_channel_types: z.array(z.number()),
    editable_fields: z.array(z.string()),
    max_channels_per_user: z.coerce.number().int().min(0),
    max_models_per_channel: z.coerce.number().int().min(0),
    group_ratio: z.coerce.number().min(0).max(1000),
    model_presets: z.array(z.string()),
    default_models: z.string(),
    default_test_model: z.string(),
    default_priority: z.coerce.number().int().min(-1000).max(1000),
    default_weight: z.coerce.number().int().min(0).max(1000),
    default_base_url: z.string(),
    default_model_mapping: z.string(),
    default_param_override: z.string(),
    default_header_override: z.string(),
    default_force_format: z.boolean(),
    default_thinking_to_content: z.boolean(),
    default_system_prompt: z.string(),
    base_url_presets: z.array(z.string()),
    test_model_presets: z.array(z.string()),
    system_prompt_presets: z.array(z.string()),
  }),
})

type BYOKFormInput = z.input<typeof byokSchema>
type BYOKFormValues = z.output<typeof byokSchema>

type FlatBYOKDefaults = {
  'byok_setting.field_rules': string
  'byok_setting.enabled': boolean
  'byok_setting.allow_custom_base_url': boolean
  'byok_setting.allowed_channel_types': number[]
  'byok_setting.editable_fields': string[]
  'byok_setting.max_channels_per_user': number
  'byok_setting.max_models_per_channel': number
  'byok_setting.group_ratio': number
  'byok_setting.model_presets': string[]
  'byok_setting.default_models': string
  'byok_setting.default_test_model': string
  'byok_setting.default_priority': number
  'byok_setting.default_weight': number
  'byok_setting.default_base_url': string
  'byok_setting.default_model_mapping': string
  'byok_setting.default_param_override': string
  'byok_setting.default_header_override': string
  'byok_setting.default_force_format': boolean
  'byok_setting.default_thinking_to_content': boolean
  'byok_setting.default_system_prompt': string
  'byok_setting.base_url_presets': string[]
  'byok_setting.test_model_presets': string[]
  'byok_setting.system_prompt_presets': string[]
}

const EDITABLE_FIELD_LABELS: Record<string, string> = {
  [PERSONAL_CHANNEL_FIELD.NAME]: 'Name',
  [PERSONAL_CHANNEL_FIELD.BASE_URL]: 'Base URL',
  [PERSONAL_CHANNEL_FIELD.KEY]: 'API Key',
  [PERSONAL_CHANNEL_FIELD.MODELS]: 'Models',
  [PERSONAL_CHANNEL_FIELD.TEST_MODEL]: 'Test Model',
  [PERSONAL_CHANNEL_FIELD.MODEL_MAPPING]: 'Model Mapping',
  [PERSONAL_CHANNEL_FIELD.PRIORITY]: 'Priority',
  [PERSONAL_CHANNEL_FIELD.WEIGHT]: 'Weight',
  [PERSONAL_CHANNEL_FIELD.PARAM_OVERRIDE]: 'Parameter Override',
  [PERSONAL_CHANNEL_FIELD.HEADER_OVERRIDE]: 'Header Override',
  [PERSONAL_CHANNEL_FIELD.FORCE_FORMAT]: 'Force Format',
  [PERSONAL_CHANNEL_FIELD.THINKING_TO_CONTENT]: 'Thinking to Content',
  [PERSONAL_CHANNEL_FIELD.SYSTEM_PROMPT]: 'System Prompt',
}

const ruleAreas: Record<string, string> = {
  name: 'connection',
  base_url: 'connection',
  models: 'connection',
  test_model: 'routing',
  model_mapping: 'routing',
  priority: 'routing',
  weight: 'routing',
  param_override: 'request',
  header_override: 'request',
  force_format: 'request',
  thinking_to_content: 'request',
  system_prompt: 'request',
}
const ruleLabels = Object.entries({
  ...EDITABLE_FIELD_LABELS,
  ...Object.fromEntries(
    Object.entries(personalOptions).map(([name, option]) => [
      name,
      option.label,
    ])
  ),
})
const buildFormDefaults = (defaults: FlatBYOKDefaults): BYOKFormInput => ({
  byok_setting: {
    field_rules: personalFieldRulesSchema.parse(
      JSON.parse(defaults['byok_setting.field_rules'] || '{}') ?? {}
    ),
    enabled: defaults['byok_setting.enabled'],
    allow_custom_base_url: defaults['byok_setting.allow_custom_base_url'],
    allowed_channel_types: defaults['byok_setting.allowed_channel_types'],
    editable_fields: defaults['byok_setting.editable_fields'],
    max_channels_per_user: defaults['byok_setting.max_channels_per_user'],
    max_models_per_channel: defaults['byok_setting.max_models_per_channel'],
    group_ratio: defaults['byok_setting.group_ratio'],
    model_presets: defaults['byok_setting.model_presets'],
    default_models: defaults['byok_setting.default_models'] ?? '',
    default_test_model: defaults['byok_setting.default_test_model'] ?? '',
    default_priority: defaults['byok_setting.default_priority'],
    default_weight: defaults['byok_setting.default_weight'],
    default_base_url: defaults['byok_setting.default_base_url'] ?? '',
    default_model_mapping: defaults['byok_setting.default_model_mapping'] ?? '',
    default_param_override:
      defaults['byok_setting.default_param_override'] ?? '',
    default_header_override:
      defaults['byok_setting.default_header_override'] ?? '',
    default_force_format: defaults['byok_setting.default_force_format'],
    default_thinking_to_content:
      defaults['byok_setting.default_thinking_to_content'],
    default_system_prompt: defaults['byok_setting.default_system_prompt'] ?? '',
    base_url_presets: defaults['byok_setting.base_url_presets'] ?? [],
    test_model_presets: defaults['byok_setting.test_model_presets'] ?? [],
    system_prompt_presets: defaults['byok_setting.system_prompt_presets'] ?? [],
  },
})

const normalizeFormValues = (values: BYOKFormValues): FlatBYOKDefaults => ({
  'byok_setting.field_rules': JSON.stringify(values.byok_setting.field_rules),
  'byok_setting.enabled': values.byok_setting.enabled,
  'byok_setting.allow_custom_base_url':
    values.byok_setting.allow_custom_base_url,
  'byok_setting.allowed_channel_types':
    values.byok_setting.allowed_channel_types,
  'byok_setting.editable_fields': values.byok_setting.editable_fields,
  'byok_setting.max_channels_per_user':
    values.byok_setting.max_channels_per_user,
  'byok_setting.max_models_per_channel':
    values.byok_setting.max_models_per_channel,
  'byok_setting.group_ratio': values.byok_setting.group_ratio,
  'byok_setting.model_presets': values.byok_setting.model_presets,
  'byok_setting.default_models': values.byok_setting.default_models ?? '',
  'byok_setting.default_test_model':
    values.byok_setting.default_test_model ?? '',
  'byok_setting.default_priority': values.byok_setting.default_priority,
  'byok_setting.default_weight': values.byok_setting.default_weight,
  'byok_setting.default_base_url': values.byok_setting.default_base_url ?? '',
  'byok_setting.default_model_mapping':
    values.byok_setting.default_model_mapping ?? '',
  'byok_setting.default_param_override':
    values.byok_setting.default_param_override ?? '',
  'byok_setting.default_header_override':
    values.byok_setting.default_header_override ?? '',
  'byok_setting.default_force_format': values.byok_setting.default_force_format,
  'byok_setting.default_thinking_to_content':
    values.byok_setting.default_thinking_to_content,
  'byok_setting.default_system_prompt':
    values.byok_setting.default_system_prompt ?? '',
  'byok_setting.base_url_presets': values.byok_setting.base_url_presets,
  'byok_setting.test_model_presets': values.byok_setting.test_model_presets,
  'byok_setting.system_prompt_presets':
    values.byok_setting.system_prompt_presets,
})

function isEqual(a: unknown, b: unknown): boolean {
  if (Array.isArray(a) && Array.isArray(b)) {
    return JSON.stringify(a) === JSON.stringify(b)
  }
  return a === b
}

type BYOKSectionProps = {
  defaultValues: FlatBYOKDefaults
}

export function BYOKSection({ defaultValues }: BYOKSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const queryClient = useQueryClient()

  const formDefaults = useMemo(
    () => buildFormDefaults(defaultValues),
    [defaultValues]
  )

  const form = useForm<BYOKFormInput, unknown, BYOKFormValues>({
    resolver: zodResolver(byokSchema),
    defaultValues: formDefaults,
  })

  const baselineRef = useRef<FlatBYOKDefaults>(defaultValues)
  const baselineSerializedRef = useRef<string>(JSON.stringify(defaultValues))

  useEffect(() => {
    const serialized = JSON.stringify(defaultValues)
    if (serialized === baselineSerializedRef.current) return
    baselineRef.current = defaultValues
    baselineSerializedRef.current = serialized
    form.reset(buildFormDefaults(defaultValues))
  }, [defaultValues, form])

  const channelTypeOptions = useMemo(
    () =>
      CHANNEL_TYPE_OPTIONS.map((option) => ({
        value: String(option.value),
        label: t(option.label),
      })),
    [t]
  )

  const editable = form.watch('byok_setting.editable_fields')
  const modes = [
    { value: 'free', label: t('Free input') },
    { value: 'choices', label: t('Only listed values') },
    { value: 'fixed', label: t('Fixed value') },
  ]
  const onSubmit = async (values: BYOKFormValues) => {
    for (const [name, rule] of Object.entries(
      values.byok_setting.field_rules
    )) {
      rule.values = rule.values.map((value) => value.trim())
      if (rule.mode === 'choices') {
        rule.values = [...new Set(rule.values.filter(Boolean))]
      }
      if (rule.mode === 'choices' && !rule.values.length) {
        toast.error(
          t('Add at least one choice for {{field}}', {
            field: t(
              EDITABLE_FIELD_LABELS[name] ??
                personalOptions[name]?.label ??
                name
            ),
          })
        )
        return
      }
    }
    const normalized = normalizeFormValues(values)
    const changedKeys = (
      Object.keys(normalized) as Array<keyof FlatBYOKDefaults>
    ).filter((key) => !isEqual(normalized[key], baselineRef.current[key]))

    if (changedKeys.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const key of changedKeys) {
      const value = normalized[key]
      await updateOption.mutateAsync({
        key,
        value: Array.isArray(value) ? JSON.stringify(value) : value,
      })
    }

    void queryClient.invalidateQueries({
      queryKey: PERSONAL_CHANNEL_META_QUERY_KEY,
    })
    baselineRef.current = normalized
    baselineSerializedRef.current = JSON.stringify(normalized)
    form.reset(buildFormDefaults(normalized))
  }

  return (
    <SettingsSection title={t('Personal Channels (BYOK)')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />

          <Alert>
            <AlertDescription>
              {t(
                'Let users bring their own upstream key and address. Every personal channel lands in a group named byok_<user id> that only its owner can reach, and requests through it are billed at the ratio below.'
              )}
            </AlertDescription>
          </Alert>

          <FormField
            control={form.control}
            name='byok_setting.enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable Personal Channels')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Master switch. When off, users cannot create or edit personal channels, but existing ones keep serving their owner'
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
            name='byok_setting.allow_custom_base_url'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Allow custom upstream addresses')}</FormLabel>
                  <FormDescription>
                    {t(
                      'When off, users must use the built-in address of the selected channel type'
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
            name='byok_setting.allowed_channel_types'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Allowed channel types')}</FormLabel>
                <FormControl>
                  <MultiSelect
                    options={channelTypeOptions}
                    selected={(field.value ?? []).map(String)}
                    onChange={(values) => {
                      const parsed = values
                        .map((value) => Number(value))
                        .filter((value) => Number.isFinite(value))
                      field.onChange(parsed)
                    }}
                    placeholder={t('Select the channel types users may pick')}
                    emptyText={t('No channel type found.')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Only these types appear in the user form. Leave empty to allow none.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.editable_fields'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Allow key changes after creation')}</FormLabel>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value.includes('key')}
                    onCheckedChange={(checked) =>
                      field.onChange(
                        checked
                          ? [...field.value, 'key']
                          : field.value.filter((name) => name !== 'key')
                      )
                    }
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
          <FormField
            control={form.control}
            name='byok_setting.field_rules'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Field rules')}</FormLabel>
                <FormDescription>
                  {t(
                    'Rules apply when creating or saving a channel. Enter one choice per line. Values are visible to users. Do not enter secrets.'
                  )}
                </FormDescription>
                <Tabs defaultValue='connection'>
                  <TabsList variant='line' className='h-auto flex-wrap'>
                    <TabsTrigger value='connection'>
                      {t('Connection & Models')}
                    </TabsTrigger>
                    <TabsTrigger value='quick'>
                      {t('Quick options')}
                    </TabsTrigger>
                    <TabsTrigger value='routing'>
                      {t('Routing & Mapping')}
                    </TabsTrigger>
                    <TabsTrigger value='request'>
                      {t('Request & Response')}
                    </TabsTrigger>
                    <TabsTrigger value='other'>
                      {t('Other Settings')}
                    </TabsTrigger>
                  </TabsList>
                  {['connection', 'quick', 'routing', 'request', 'other'].map(
                    (area) => (
                      <TabsContent key={area} value={area}>
                        <div className='divide-y rounded-lg border px-4'>
                          {ruleLabels
                            .filter(
                              ([name]) =>
                                (personalOptions[name]?.area ??
                                  ruleAreas[name]) === area
                            )
                            .map(([name, label]) => {
                              const rule = field.value[name]
                              const kind =
                                personalOptions[name]?.kind ??
                                ([
                                  'force_format',
                                  'thinking_to_content',
                                ].includes(name)
                                  ? 'bool'
                                  : 'text')
                              const available = fieldChoices[kind]?.map(
                                (value) => {
                                  let label = value
                                  if (value === 'true') label = t('Enabled')
                                  if (value === 'false') label = t('Disabled')
                                  return { value, label }
                                }
                              )
                              const inherited = editable.includes(name)
                                ? t('Free input')
                                : t('Locked')
                              const fallback = personalOptions[name]
                                ? t('Disabled')
                                : `${t('Default')} · ${inherited}`
                              const update = (values: string[]) =>
                                field.onChange({
                                  ...field.value,
                                  [name]: { mode: rule?.mode, values },
                                })
                              const title = t(label)
                              let editor = null
                              if (rule?.mode === 'choices') {
                                editor = available ? (
                                  <MultiSelect
                                    options={available}
                                    selected={rule.values ?? []}
                                    onChange={update}
                                    placeholder={title}
                                  />
                                ) : (
                                  <Textarea
                                    aria-label={title}
                                    rows={2}
                                    value={(rule.values ?? []).join('\n')}
                                    onChange={(event) =>
                                      update(event.target.value.split('\n'))
                                    }
                                  />
                                )
                              } else if (rule?.mode === 'fixed') {
                                editor = available ? (
                                  <Combobox
                                    aria-label={title}
                                    options={available}
                                    value={rule.values?.[0]}
                                    onValueChange={(val) =>
                                      val && update([val])
                                    }
                                  />
                                ) : (
                                  <Textarea
                                    rows={1}
                                    aria-label={title}
                                    value={rule.values?.[0] ?? ''}
                                    onChange={(event) =>
                                      update([event.target.value])
                                    }
                                  />
                                )
                              }
                              return (
                                <div
                                  key={name}
                                  className='grid items-center gap-3 py-3 md:grid-cols-[minmax(10rem,1fr)_12rem_2fr]'
                                >
                                  <span className='text-sm font-medium'>
                                    {title}
                                  </span>
                                  <Combobox
                                    aria-label={`${title} · ${t('Mode')}`}
                                    options={[
                                      { value: 'inherit', label: fallback },
                                      ...modes,
                                    ]}
                                    value={rule?.mode ?? 'inherit'}
                                    onValueChange={(mode: string | null) => {
                                      if (!mode || mode === rule?.mode) return
                                      const next = { ...field.value }
                                      if (mode === 'inherit') delete next[name]
                                      else if (
                                        mode === 'free' ||
                                        mode === 'choices' ||
                                        mode === 'fixed'
                                      ) {
                                        let values: string[] = []
                                        if (mode === 'fixed') {
                                          values = [
                                            rule?.values?.[0] ??
                                              available?.[0]?.value ??
                                              '',
                                          ]
                                        }
                                        if (mode === 'choices') {
                                          values =
                                            rule?.values?.filter(Boolean) ?? []
                                        }
                                        next[name] = { mode, values }
                                      }
                                      field.onChange(next)
                                    }}
                                  />
                                  {editor}
                                </div>
                              )
                            })}
                        </div>
                      </TabsContent>
                    )
                  )}
                </Tabs>
                <FormMessage />
              </FormItem>
            )}
          />
          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='byok_setting.max_channels_per_user'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max channels per user')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormDescription>{t('0 means unlimited')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.max_models_per_channel'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max models per channel')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormDescription>{t('0 means unlimited')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.group_ratio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('BYOK group ratio')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      max={1000}
                      step={0.1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Billing multiplier for every byok_<user id> group')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.default_priority'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default priority')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={-1000}
                      max={1000}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Applied when a new personal channel is created')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.default_weight'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default weight')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      max={1000}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Applied when a new personal channel is created')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsFormGrid>

          <FormField
            control={form.control}
            name='byok_setting.model_presets'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Model presets')}</FormLabel>
                <FormControl>
                  <TagInput
                    value={field.value ?? []}
                    onChange={field.onChange}
                    placeholder={t('Add model names...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Models offered for selection in the user form. Users can still enter other names if models are editable.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='byok_setting.default_models'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default models')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='gpt-4o-mini,claude-sonnet-5'
                      {...field}
                      value={field.value ?? ''}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Comma separated, pre-filled when creating a channel')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.default_test_model'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default test model')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='gpt-4o-mini'
                      {...field}
                      value={field.value ?? ''}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Pre-filled in the test dialog for new channels')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsFormGrid>

          <FormField
            control={form.control}
            name='byok_setting.base_url_presets'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Base URL presets')}</FormLabel>
                <FormControl>
                  <TagInput
                    value={field.value ?? []}
                    onChange={field.onChange}
                    placeholder={t('Add upstream addresses...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Suggested addresses for the editable Base URL field. Users can still type another address.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.test_model_presets'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Test model presets')}</FormLabel>
                <FormControl>
                  <TagInput
                    value={field.value ?? []}
                    onChange={field.onChange}
                    placeholder={t('Add model names...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Suggested values for the editable Test Model field. Users can still type another model.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.system_prompt_presets'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('System prompt presets')}</FormLabel>
                <FormControl>
                  <TagInput
                    value={field.value ?? []}
                    onChange={field.onChange}
                    placeholder={t('Add system prompts...')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Suggested values for the editable System Prompt field. Users can still write their own.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.default_base_url'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default Base URL')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder='https://api.example.com'
                    {...field}
                    value={field.value ?? ''}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Pre-filled when a user opens the create form and the Base URL is editable.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.default_system_prompt'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default system prompt')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('Optional initial prompt')}
                    {...field}
                    value={field.value ?? ''}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Pre-filled when a user opens the create form and the system prompt is editable.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='byok_setting.default_model_mapping'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default model mapping')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder='{"request-model":"actual-model"}'
                    {...field}
                    value={field.value ?? ''}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'JSON pre-filled when a user opens the create form and model mapping is editable.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='byok_setting.default_param_override'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default parameter override')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='{"temperature":0.7}'
                      {...field}
                      value={field.value ?? ''}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('JSON pre-filled when parameter override is editable')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='byok_setting.default_header_override'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default header override')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='{"X-Custom-Header":"value"}'
                      {...field}
                      value={field.value ?? ''}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('JSON pre-filled when header override is editable')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsFormGrid>

          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='byok_setting.default_force_format'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Force format by default')}</FormLabel>
                    <FormDescription>
                      {t('Initial value of the editable Force Format switch')}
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
              name='byok_setting.default_thinking_to_content'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Thinking to Content by default')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Initial value of the editable Thinking to Content switch'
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
          </SettingsFormGrid>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
