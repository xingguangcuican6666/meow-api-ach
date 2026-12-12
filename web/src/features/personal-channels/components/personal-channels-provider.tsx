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

import { useQueryClient } from '@tanstack/react-query'
import React, { useCallback, useState } from 'react'

import useDialogState from '@/hooks/use-dialog'

import {
  PERSONAL_CHANNELS_QUERY_KEY,
  PERSONAL_CHANNEL_META_QUERY_KEY,
} from '../constants'
import type { PersonalChannel } from '../types'

export type PersonalChannelsDialogType = 'create' | 'update' | 'delete' | 'test'

type PersonalChannelsContextType = {
  open: PersonalChannelsDialogType | null
  setOpen: (value: PersonalChannelsDialogType | null) => void
  currentRow: PersonalChannel | null
  setCurrentRow: React.Dispatch<React.SetStateAction<PersonalChannel | null>>
  triggerRefresh: () => void
}

const PersonalChannelsContext =
  React.createContext<PersonalChannelsContextType | null>(null)

export function PersonalChannelsProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useDialogState<PersonalChannelsDialogType>(null)
  const [currentRow, setCurrentRow] = useState<PersonalChannel | null>(null)

  const triggerRefresh = useCallback(() => {
    void queryClient.invalidateQueries({
      queryKey: PERSONAL_CHANNELS_QUERY_KEY,
    })
    // A channel create/delete changes the remaining quota, and an update can
    // change which models a user may reach.
    void queryClient.invalidateQueries({
      queryKey: PERSONAL_CHANNEL_META_QUERY_KEY,
    })
  }, [queryClient])

  return (
    <PersonalChannelsContext
      value={{ open, setOpen, currentRow, setCurrentRow, triggerRefresh }}
    >
      {children}
    </PersonalChannelsContext>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export const usePersonalChannels = () => {
  const context = React.useContext(PersonalChannelsContext)

  if (!context) {
    throw new Error(
      'usePersonalChannels has to be used within <PersonalChannelsProvider>'
    )
  }

  return context
}
