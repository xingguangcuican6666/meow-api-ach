// Copyright (C) 2026 xingguangcuican6666
// Part of new-api (AGPLv3). https://github.com/QuantumNous/new-api
import { expect, it, vi } from 'vitest'

import { getChannels } from '../../api'
import type { Channel } from '../../types'
import { collectChannelConfigurations } from '../channel-actions'

vi.mock('../../api', () => ({ getChannels: vi.fn() }))

function page(p: number, id: number) {
  return {
    success: true,
    data: {
      page: p,
      page_size: 1,
      total: 2,
      items: [{ id, key: 'secret', status: id, models: 'test' } as Channel],
    },
  }
}

it('exports all pages including disabled channels without the key field', async () => {
  vi.mocked(getChannels)
    .mockResolvedValueOnce(page(1, 2))
    .mockResolvedValueOnce(page(2, 1))
  await expect(collectChannelConfigurations()).resolves.toEqual([
    { id: 2, status: 2, models: 'test' },
    { id: 1, status: 1, models: 'test' },
  ])
  expect(getChannels).toHaveBeenLastCalledWith({
    p: 2,
    page_size: 100,
    id_sort: true,
    tag_mode: false,
  })
})

it('rejects incomplete exports when pages overlap or a request fails', async () => {
  vi.mocked(getChannels)
    .mockResolvedValueOnce(page(1, 2))
    .mockResolvedValueOnce(page(2, 2))
  await expect(collectChannelConfigurations()).rejects.toThrow()
  vi.mocked(getChannels)
    .mockResolvedValueOnce(page(1, 2))
    .mockResolvedValueOnce({ success: false })
  await expect(collectChannelConfigurations()).rejects.toThrow()
})
