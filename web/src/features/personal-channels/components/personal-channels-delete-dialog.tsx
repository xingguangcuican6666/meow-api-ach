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

import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { handleServerError } from '@/lib/handle-server-error'

import { deletePersonalChannel } from '../api'
import { ERROR_MESSAGES, SUCCESS_MESSAGES } from '../constants'
import { usePersonalChannels } from './personal-channels-provider'

type PersonalChannelsDeleteDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function PersonalChannelsDeleteDialog(
  props: PersonalChannelsDeleteDialogProps
) {
  const { t } = useTranslation()
  const { currentRow, triggerRefresh, setCurrentRow } = usePersonalChannels()
  const [isDeleting, setIsDeleting] = useState(false)

  const handleDelete = async () => {
    if (!currentRow) return
    setIsDeleting(true)
    try {
      const result = await deletePersonalChannel(currentRow.id)
      if (!result.success) {
        handleServerError(result, t(ERROR_MESSAGES.DELETE_FAILED))
        return
      }
      toast.success(t(SUCCESS_MESSAGES.DELETED))
      props.onOpenChange(false)
      setCurrentRow(null)
      triggerRefresh()
    } catch (error) {
      handleServerError(error, t(ERROR_MESSAGES.DELETE_FAILED))
    } finally {
      setIsDeleting(false)
    }
  }

  return (
    <ConfirmDialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      destructive
      title={t('Delete personal channel')}
      desc={
        currentRow
          ? t(
              'Delete "{{name}}"? Tokens pinned to this channel stop reaching its upstream immediately.',
              { name: currentRow.name }
            )
          : t('This personal channel will be deleted.')
      }
      confirmText={t('Delete')}
      isLoading={isDeleting}
      handleConfirm={() => void handleDelete()}
    />
  )
}
