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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, test, vi } from 'vitest'

import { ChannelErrorGroupCard } from '../components/channel-error-group-card'
import type { ChannelErrorGroup } from '../types'

const group: ChannelErrorGroup = {
  channelId: 7,
  channelName: 'upstream-a',
  entries: [
    {
      channel_id: 7,
      channel_name: 'upstream-a',
      model: 'aa',
      origin_model: 'aa',
      error_code: 'bad_response',
      error_type: 'openai_error',
      status_code: 500,
      message: 'boom',
      failed_at: 1,
      request_id: '',
      upstream_request_id: '',
    },
  ],
}

function renderCard(props: {
  canEdit?: boolean
  isDisabling?: boolean
  disabled?: boolean
  isEnabling?: boolean
  onDisable?: () => void
  onEnable?: () => void
}) {
  const onDisable = props.onDisable ?? vi.fn()
  const onEnable = props.onEnable ?? vi.fn()
  render(
    <ChannelErrorGroupCard
      group={group}
      collapsed={false}
      onToggle={vi.fn()}
      testingModel={null}
      isDisabling={props.isDisabling ?? false}
      disabled={props.disabled ?? false}
      isEnabling={props.isEnabling ?? false}
      canTest={false}
      canEdit={props.canEdit ?? true}
      onTest={vi.fn()}
      onEdit={vi.fn()}
      onDisable={onDisable}
      onEnable={onEnable}
    />
  )
  return { onDisable, onEnable }
}

describe('ChannelErrorGroupCard disable action', () => {
  test('asks the group callback from the header button', async () => {
    const user = userEvent.setup()
    const { onDisable } = renderCard({})
    const header = screen.getByRole('button', { name: /upstream-a/ })
    const headerActions = header.parentElement

    expect(headerActions).not.toBeNull()
    await user.click(
      within(headerActions as HTMLElement).getByRole('button', {
        name: /^Disable$/,
      })
    )

    expect(onDisable).toHaveBeenCalledWith(7)
  })

  test('asks the group callback from a model row too', async () => {
    const user = userEvent.setup()
    const { onDisable } = renderCard({})
    const disableButtons = screen.getAllByRole('button', {
      name: /^Disable$/,
    })

    await user.click(disableButtons.at(-1) as HTMLElement)

    expect(onDisable).toHaveBeenCalledWith(7)
  })

  test('disables the controls without edit permission', () => {
    renderCard({ canEdit: false })
    for (const button of screen.getAllByRole('button', {
      name: /^Disable$/,
    })) {
      expect(button).toBeDisabled()
    }
  })

  test('keeps the controls disabled while the request runs', () => {
    renderCard({ isDisabling: true })
    for (const button of screen.getAllByRole('button', {
      name: /^Disable$/,
    })) {
      expect(button).toBeDisabled()
    }
  })
})

describe('ChannelErrorGroupCard retained disabled channel', () => {
  test('shows an enable action instead of disable while retained', async () => {
    const user = userEvent.setup()
    const { onEnable } = renderCard({ disabled: true })

    expect(
      screen.queryAllByRole('button', { name: /^Disable$/ })
    ).toHaveLength(0)
    expect(screen.getByText('Disabled')).toBeTruthy()

    const enableButtons = screen.getAllByRole('button', { name: /^Enable$/ })
    expect(enableButtons).toHaveLength(2)
    await user.click(enableButtons[0])

    expect(onEnable).toHaveBeenCalledWith(7)
  })

  test('offers enable from a model row as well', async () => {
    const user = userEvent.setup()
    const { onEnable } = renderCard({ disabled: true })

    await user.click(
      screen.getAllByRole('button', { name: /^Enable$/ }).at(-1) as HTMLElement
    )

    expect(onEnable).toHaveBeenCalledWith(7)
  })

  test('disables the enable controls without edit permission', () => {
    renderCard({ disabled: true, canEdit: false })
    for (const button of screen.getAllByRole('button', { name: /^Enable$/ })) {
      expect(button).toBeDisabled()
    }
  })
})
