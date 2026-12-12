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

import { PersonalChannelTestDialog } from './personal-channel-test-dialog'
import { PersonalChannelsDeleteDialog } from './personal-channels-delete-dialog'
import { PersonalChannelsMutateDrawer } from './personal-channels-mutate-drawer'
import { usePersonalChannels } from './personal-channels-provider'

export function PersonalChannelsDialogs() {
  const { open, setOpen, currentRow } = usePersonalChannels()

  return (
    <>
      <PersonalChannelsMutateDrawer
        open={open === 'create' || open === 'update'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        currentRow={open === 'update' ? currentRow : null}
      />
      <PersonalChannelsDeleteDialog
        open={open === 'delete'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
      />
      <PersonalChannelTestDialog
        open={open === 'test'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
      />
    </>
  )
}
