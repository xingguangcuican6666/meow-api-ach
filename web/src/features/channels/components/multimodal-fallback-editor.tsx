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

import { ArrowDown, ArrowUp, ImageOff, Plus, Trash2 } from 'lucide-react'
import { useMemo } from 'react'
import { useFieldArray, useWatch, type Control } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import type { Channel } from '@/features/channels/types'
import { cn } from '@/lib/utils'

import type { ChannelConfigurationStatus } from '../lib/channel-configuration'
import type { ChannelFormValues } from '../lib/channel-form'
import { buildFallbackChannelOptions } from '../lib/multimodal-fallback-options'
import { ChannelConfigurationStatusIndicator } from './drawers/channel-configuration'

type MultimodalFallbackEditorProps = {
  control: Control<ChannelFormValues>
  status: ChannelConfigurationStatus
  className: string
  disabled: boolean
  channels: Pick<Channel, 'id' | 'name' | 'status'>[]
}

/**
 * Ordered fallback targets for this channel's multimodal requests: for every
 * source model the administrator lists, in priority order, the destinations a
 * media-carrying request must use instead. A destination pins a channel, names
 * a replacement model that the gateway routes on its own, or both.
 */
export function MultimodalFallbackEditor(props: MultimodalFallbackEditorProps) {
  const { t } = useTranslation()
  const rules = useWatch({
    control: props.control,
    name: 'multimodal_fallback.rules',
  })
  const { fields, append, remove, update } = useFieldArray({
    control: props.control,
    name: 'multimodal_fallback.rules',
  })

  const savedChannelIds = useMemo(
    () =>
      (rules ?? []).flatMap((rule) =>
        (rule?.targets ?? []).map((target) => target.channel_id ?? 0)
      ),
    [rules]
  )
  const channelOptions = useMemo(
    () =>
      buildFallbackChannelOptions(props.channels, savedChannelIds, {
        unavailable: t('Unavailable'),
        notFound: t('Not found'),
      }),
    [props.channels, savedChannelIds, t]
  )

  return (
    <div className={cn('space-y-4 scroll-mt-4', props.className)}>
      <div className='flex items-center gap-3'>
        <IconBadge tone='neutral' size='md'>
          <ImageOff className='size-4' />
        </IconBadge>
        <h3 className='min-w-0 flex-1 text-sm font-semibold tracking-tight'>
          {t('Multimodal upstream fallback')}
        </h3>
        <ChannelConfigurationStatusIndicator status={props.status} />
      </div>
      <fieldset
        disabled={props.disabled}
        className='space-y-4 disabled:opacity-60'
      >
        <p className='text-muted-foreground text-sm'>
          {t(
            'When a request for one of the models below still carries images, files or audio, it goes to the first usable target instead of this channel. Leave the channel empty to send it to the target model through normal routing. Text-only requests keep using this channel.'
          )}
        </p>
        {(rules ?? []).length === 0 ? (
          <EmptyState
            icon={ImageOff}
            title={t('No multimodal fallback configured')}
            description={t(
              'Add a model, then pick a channel, a replacement model, or both for its multimodal requests.'
            )}
            className='min-h-32'
          />
        ) : (
          <div className='space-y-4'>
            {(rules ?? []).map((rule, ruleIndex) => {
              const ruleRowId = fields[ruleIndex]?.id ?? `rule-${ruleIndex}`
              return (
                <div
                  key={ruleRowId}
                  className='border-border space-y-3 rounded-md border p-3'
                >
                  <div className='flex items-end gap-2'>
                    <FormField
                      control={props.control}
                      name={`multimodal_fallback.rules.${ruleIndex}.model`}
                      render={({ field }) => (
                        <FormItem className='flex-1'>
                          <FormLabel>{t('Model')}</FormLabel>
                          <FormControl>
                            <Input
                              placeholder='deepseek-vl2'
                              {...field}
                              value={field.value ?? ''}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon'
                      aria-label={t('Remove fallback rule')}
                      onClick={() => remove(ruleIndex)}
                    >
                      <Trash2 aria-hidden='true' />
                    </Button>
                  </div>
                  <div className='space-y-2'>
                    {(rule?.targets ?? []).map((_target, targetIndex) => (
                      <div
                        // eslint-disable-next-line react/no-array-index-key -- Targets are an ordered list without their own identity; the index is their position in the priority order and the row stays a controlled field.
                        key={`${ruleRowId}-target-${targetIndex}`}
                        className='flex items-end gap-2'
                        role='group'
                        aria-label={t('Fallback target {{index}}', {
                          index: targetIndex + 1,
                        })}
                      >
                        <div className='text-muted-foreground w-5 pb-2 text-center text-sm'>
                          {targetIndex + 1}
                        </div>
                        <FormField
                          control={props.control}
                          name={`multimodal_fallback.rules.${ruleIndex}.targets.${targetIndex}.channel_id`}
                          render={({ field }) => (
                            <FormItem className='flex-1'>
                              <FormLabel>{t('Target channel')}</FormLabel>
                              <FormControl>
                                <Combobox
                                  options={channelOptions}
                                  value={
                                    (field.value ?? 0) > 0
                                      ? String(field.value)
                                      : ''
                                  }
                                  onValueChange={(value) =>
                                    field.onChange(value ? Number(value) : 0)
                                  }
                                  placeholder={t('Any channel')}
                                  aria-label={t('Target channel')}
                                />
                              </FormControl>
                              <FormMessage />
                            </FormItem>
                          )}
                        />
                        <FormField
                          control={props.control}
                          name={`multimodal_fallback.rules.${ruleIndex}.targets.${targetIndex}.model`}
                          render={({ field }) => (
                            <FormItem className='flex-1'>
                              <FormLabel>{t('Target model')}</FormLabel>
                              <FormControl>
                                <Input
                                  placeholder={t('Same as requested model')}
                                  {...field}
                                  value={field.value ?? ''}
                                />
                              </FormControl>
                              <FormMessage />
                            </FormItem>
                          )}
                        />
                        <div className='flex items-center pb-1'>
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon'
                            disabled={targetIndex === 0}
                            aria-label={t('Move up')}
                            onClick={() =>
                              update(ruleIndex, {
                                ...rule,
                                targets: moveItem(
                                  rule?.targets ?? [],
                                  targetIndex,
                                  -1
                                ),
                              })
                            }
                          >
                            <ArrowUp aria-hidden='true' />
                          </Button>
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon'
                            disabled={
                              targetIndex === (rule?.targets?.length ?? 0) - 1
                            }
                            aria-label={t('Move down')}
                            onClick={() =>
                              update(ruleIndex, {
                                ...rule,
                                targets: moveItem(
                                  rule?.targets ?? [],
                                  targetIndex,
                                  1
                                ),
                              })
                            }
                          >
                            <ArrowDown aria-hidden='true' />
                          </Button>
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon'
                            aria-label={t('Remove fallback target')}
                            onClick={() =>
                              update(ruleIndex, {
                                ...rule,
                                targets: (rule?.targets ?? []).filter(
                                  (_item, itemIndex) =>
                                    itemIndex !== targetIndex
                                ),
                              })
                            }
                          >
                            <Trash2 aria-hidden='true' />
                          </Button>
                        </div>
                      </div>
                    ))}
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={() =>
                        update(ruleIndex, {
                          ...rule,
                          targets: [
                            ...(rule?.targets ?? []),
                            { channel_id: 0, model: '' },
                          ],
                        })
                      }
                    >
                      <Plus aria-hidden='true' data-icon='inline-start' />
                      {t('Add target')}
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() =>
            append({
              model: '',
              targets: [{ channel_id: 0, model: '' }],
            })
          }
        >
          <Plus aria-hidden='true' data-icon='inline-start' />
          {t('Add fallback rule')}
        </Button>
      </fieldset>
    </div>
  )
}

function moveItem<T>(items: T[], index: number, offset: number): T[] {
  const target = index + offset
  if (target < 0 || target >= items.length) {
    return items
  }
  const next = [...items]
  ;[next[index], next[target]] = [next[target], next[index]]
  return next
}
