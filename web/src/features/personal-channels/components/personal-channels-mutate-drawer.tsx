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
import { ChevronDown, Server } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useForm, type SubmitErrorHandler } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { IconBadge } from '@/components/ui/icon-badge'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  ChannelQuickOptionBar,
  type QuickOption,
} from '@/features/channels/components/channel-quick-options'
import { ChannelTypeLogo } from '@/features/channels/components/channel-type-badge'
import {
  PassthroughWarningDialog,
  type PassthroughKind,
} from '@/features/channels/components/dialogs/passthrough-warning-dialog'
import { ChannelProviderPicker } from '@/features/channels/components/drawers/channel-provider-picker'
import { getChannelTypeLabel } from '@/features/channels/lib'
import type { ChannelConfigurationSection } from '@/features/channels/lib/channel-configuration'
import {
  getHeaderPassthroughState,
  setHeaderPassthrough,
} from '@/features/channels/lib/header-passthrough'
import { handleServerError } from '@/lib/handle-server-error'

import { createPersonalChannel, updatePersonalChannel } from '../api'
import { personalOptions, ERROR_MESSAGES, SUCCESS_MESSAGES } from '../constants'
import { usePersonalChannelMeta } from '../hooks/use-personal-channel-meta'
import {
  buildPersonalChannelFormDefaults,
  buildPersonalChannelPayload,
  getPersonalChannelConfiguration,
  getPersonalChannelFormSchema,
  type PersonalChannelFormValues,
} from '../lib'
import type { PersonalChannel } from '../types'
import { PersonalChannelFormBody } from './personal-channel-form-body'
import { usePersonalChannels } from './personal-channels-provider'

type PersonalChannelsMutateDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentRow?: PersonalChannel | null
}

export function PersonalChannelsMutateDrawer(
  props: PersonalChannelsMutateDrawerProps
) {
  const { t } = useTranslation()
  const { meta } = usePersonalChannelMeta()
  const { triggerRefresh } = usePersonalChannels()
  const isUpdate = Boolean(props.currentRow)
  const [choosing, setChoosing] = useState(false)
  const [warning, setWarning] = useState<PassthroughKind | null>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [section, setSection] =
    useState<ChannelConfigurationSection>('connection')

  const schema = useMemo(
    () => getPersonalChannelFormSchema(meta, isUpdate ? 'update' : 'create'),
    [meta, isUpdate]
  )

  const form = useForm<PersonalChannelFormValues>({
    resolver: zodResolver(schema),
    defaultValues: buildPersonalChannelFormDefaults(meta, undefined),
  })

  useEffect(() => {
    if (!props.open) return
    setChoosing(false)
    setWarning(null)
    setSection('connection')
    form.reset(
      buildPersonalChannelFormDefaults(meta, props.currentRow ?? undefined)
    )
  }, [props.open, props.currentRow, meta, form])

  const watched = form.watch()
  const quick: QuickOption[] = []
  for (const [name, option] of Object.entries(personalOptions)) {
    const rule = meta?.field_rules?.[name]
    if (option.area !== 'quick' || !rule) continue
    quick.push({
      key: name,
      label: t(option.label),
      checked: watched.options?.[name] === 'true',
      disabled:
        isSubmitting ||
        rule.mode === 'fixed' ||
        (rule.mode === 'choices' && rule.values.length < 2),
      onCheckedChange: (checked) => {
        if (name === 'pass_through_body_enabled' && checked) setWarning('body')
        else {
          form.setValue(`options.${name}`, String(checked), {
            shouldDirty: true,
          })
        }
      },
    })
  }
  const headerState = getHeaderPassthroughState(watched.header_override)
  if (
    meta?.editable_fields.includes('header_override') &&
    (!meta.field_rules?.header_override ||
      meta.field_rules.header_override.mode === 'free')
  ) {
    quick.push({
      key: 'headers',
      label: t('Pass Through Request Headers'),
      checked: headerState === 'enabled',
      disabled: isSubmitting || headerState === 'invalid',
      onCheckedChange: (checked) => {
        if (checked) setWarning('headers')
        else {
          form.setValue(
            'header_override',
            setHeaderPassthrough(watched.header_override, false),
            { shouldDirty: true }
          )
        }
      },
    })
  }
  const configuration = useMemo(
    () =>
      getPersonalChannelConfiguration(
        watched,
        meta,
        isUpdate ? 'update' : 'create'
      ),
    [watched, meta, isUpdate]
  )

  const onSubmit = async (values: PersonalChannelFormValues) => {
    const mode = isUpdate ? 'update' : 'create'
    const payload = buildPersonalChannelPayload(values, meta, mode)
    setIsSubmitting(true)
    try {
      const result =
        isUpdate && props.currentRow
          ? await updatePersonalChannel(props.currentRow.id, payload)
          : await createPersonalChannel(payload)
      if (!result.success) {
        handleServerError(
          result,
          t(
            isUpdate
              ? ERROR_MESSAGES.UPDATE_FAILED
              : ERROR_MESSAGES.CREATE_FAILED
          )
        )
        return
      }
      toast.success(
        t(isUpdate ? SUCCESS_MESSAGES.UPDATED : SUCCESS_MESSAGES.CREATED)
      )
      triggerRefresh()
      props.onOpenChange(false)
    } catch (error) {
      handleServerError(
        error,
        t(
          isUpdate ? ERROR_MESSAGES.UPDATE_FAILED : ERROR_MESSAGES.CREATE_FAILED
        )
      )
    } finally {
      setIsSubmitting(false)
    }
  }

  const onInvalid: SubmitErrorHandler<PersonalChannelFormValues> =
    useCallback(() => {
      toast.error(t('Please fix the highlighted fields before saving'))
    }, [t])

  return (
    <Sheet
      open={props.open}
      onOpenChange={(value) => {
        props.onOpenChange(value)
        if (!value) form.reset()
      }}
    >
      <SheetContent className={sideDrawerContentClassName('sm:max-w-7xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <div className='flex flex-wrap items-center gap-3'>
            <SheetTitle className='flex items-center gap-2'>
              <IconBadge tone='info' size='md'>
                <Server className='size-4' />
              </IconBadge>
              {isUpdate
                ? t('Edit personal channel')
                : t('New personal channel')}
            </SheetTitle>
            <Button
              variant='outline'
              type='button'
              disabled={
                isSubmitting ||
                isUpdate ||
                (meta?.allowed_channel_types.length ?? 0) < 2
              }
              aria-expanded={choosing}
              onClick={() => setChoosing(!choosing)}
            >
              <ChannelTypeLogo type={watched.type} size={18} />
              {t(getChannelTypeLabel(watched.type))}
              {!isUpdate && (meta?.allowed_channel_types.length ?? 0) > 1 && (
                <>
                  {choosing ? t('Back to configuration') : t('Change provider')}
                  <ChevronDown />
                </>
              )}
            </Button>
          </div>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <SheetDescription>
              {t(
                'Requests through this channel use your own upstream key and stay in a group only you can reach.'
              )}
            </SheetDescription>
            {!choosing && quick.length > 0 && (
              <ChannelQuickOptionBar options={quick} />
            )}
          </div>
        </SheetHeader>

        {/*
        The provider must sit above the body: the body reads the form through
        useFormContext, and every FormField below it needs the same provider.
        */}
        <Form {...form}>
          {choosing ? (
            <ChannelProviderPicker
              plugins={[]}
              canBindPlugin={false}
              loading={false}
              failed={false}
              onRetry={() => setChoosing(false)}
              allowedTypes={
                meta?.allowed_channel_types.map((item) => item.id) ?? []
              }
              currentProvider={{ kind: 'builtin', type: watched.type }}
              disabled={isSubmitting}
              onSelect={(target) => {
                if (target.kind !== 'builtin') return
                form.setValue('type', target.type, {
                  shouldDirty: true,
                  shouldValidate: true,
                })
                setChoosing(false)
                setSection('connection')
              }}
            />
          ) : (
            <PersonalChannelFormBody
              meta={meta}
              mode={isUpdate ? 'update' : 'create'}
              channel={props.currentRow ?? null}
              section={section}
              onSectionChange={setSection}
              configuration={configuration}
              disabled={isSubmitting}
              onSubmit={form.handleSubmit(onSubmit, onInvalid)}
            />
          )}
        </Form>
        <PassthroughWarningDialog
          open={warning !== null}
          kind={warning}
          onOpenChange={(open) => {
            if (!open) setWarning(null)
          }}
          handleConfirm={() => {
            if (warning === 'body') {
              form.setValue('options.pass_through_body_enabled', 'true', {
                shouldDirty: true,
              })
            }
            if (warning === 'headers') {
              form.setValue(
                'header_override',
                setHeaderPassthrough(watched.header_override, true),
                { shouldDirty: true }
              )
            }
            setWarning(null)
          }}
        />

        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose
            render={<Button variant='outline' disabled={isSubmitting} />}
          >
            {t('Cancel')}
          </SheetClose>
          <Button
            form='personal-channel-form'
            type='submit'
            disabled={
              isSubmitting || choosing || !meta?.allowed_channel_types.length
            }
          >
            {isUpdate ? t('Save changes') : t('Create personal channel')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
