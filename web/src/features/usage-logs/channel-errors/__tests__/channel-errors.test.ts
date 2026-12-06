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
import assert from 'node:assert/strict'

import { afterEach, describe, test } from 'vitest'

import {
  CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY,
  readCollapsedChannelIds,
  writeCollapsedChannelIds,
} from '../lib/collapse-state'
import { groupChannelLastErrors } from '../lib/group'
import type { ChannelLastError } from '../types'

function entry(
  channelId: number,
  model: string,
  failedAt: number,
  channelName = ''
): ChannelLastError {
  return {
    channel_id: channelId,
    channel_name: channelName,
    model,
    origin_model: model,
    error_code: 'bad_response',
    error_type: 'openai_error',
    status_code: 500,
    message: 'boom',
    failed_at: failedAt,
    request_id: '',
    upstream_request_id: '',
  }
}

afterEach(() => {
  window.localStorage.clear()
})

describe('groupChannelLastErrors', () => {
  test('groups models under their channel', () => {
    const groups = groupChannelLastErrors([
      entry(1, 'aa', 30, 'a'),
      entry(1, 'ab', 20, 'a'),
      entry(1, 'ac', 10, 'a'),
    ])
    assert.equal(groups.length, 1)
    assert.equal(groups[0].channelId, 1)
    assert.equal(groups[0].channelName, 'a')
    assert.deepEqual(
      groups[0].entries.map((item) => item.model),
      ['aa', 'ab', 'ac']
    )
  })

  test('orders channels and models by newest failure', () => {
    const groups = groupChannelLastErrors([
      entry(2, 'b', 10),
      entry(1, 'a', 50),
      entry(2, 'bb', 40),
    ])
    assert.deepEqual(
      groups.map((group) => group.channelId),
      [1, 2]
    )
    assert.deepEqual(
      groups[1].entries.map((item) => item.model),
      ['bb', 'b']
    )
  })

  test('returns nothing for an empty list', () => {
    assert.deepEqual(groupChannelLastErrors([]), [])
  })
})

describe('collapse state', () => {
  test('round-trips collapsed channel ids', () => {
    writeCollapsedChannelIds(new Set([3, 7]))
    assert.deepEqual([...readCollapsedChannelIds()].sort(), [3, 7])
    const raw = window.localStorage.getItem(
      CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY
    )
    assert.equal(raw, '[3,7]')
  })

  test('ignores malformed or foreign values', () => {
    window.localStorage.setItem(
      CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY,
      '{"not":"an array"}'
    )
    assert.equal(readCollapsedChannelIds().size, 0)
    window.localStorage.setItem(
      CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY,
      '["1", 2, 3]'
    )
    assert.deepEqual([...readCollapsedChannelIds()], [2, 3])
  })

  test('defaults to expanded when storage is empty', () => {
    assert.equal(readCollapsedChannelIds().size, 0)
  })
})
