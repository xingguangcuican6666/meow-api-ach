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

import { api } from '@/lib/api'

import {
  personalChannelMetaSchema,
  type PersonalChannel,
  type PersonalChannelMeta,
  type PersonalChannelRequest,
  type PersonalChannelTestResult,
} from './types'

type ApiResponse<T = unknown> = {
  success: boolean
  message?: string
  data?: T
}

export async function getPersonalChannelMeta(): Promise<
  ApiResponse<PersonalChannelMeta>
> {
  const { data } = await api.get<ApiResponse<unknown>>(
    '/api/user/personal_channels/meta'
  )
  if (!data.success) return { success: false, message: data.message }
  return { ...data, data: personalChannelMetaSchema.parse(data.data) }
}

export async function getPersonalChannels(): Promise<
  ApiResponse<PersonalChannel[]>
> {
  const response = await api.get('/api/user/personal_channels')
  return response.data
}

export async function getPersonalChannel(
  id: number
): Promise<ApiResponse<PersonalChannel>> {
  const response = await api.get(`/api/user/personal_channels/${id}`)
  return response.data
}

export async function createPersonalChannel(
  payload: PersonalChannelRequest
): Promise<ApiResponse<PersonalChannel>> {
  const response = await api.post('/api/user/personal_channels', payload)
  return response.data
}

export async function updatePersonalChannel(
  id: number,
  payload: PersonalChannelRequest
): Promise<ApiResponse<PersonalChannel>> {
  const response = await api.put(`/api/user/personal_channels/${id}`, payload)
  return response.data
}

export async function deletePersonalChannel(id: number): Promise<ApiResponse> {
  const response = await api.delete(`/api/user/personal_channels/${id}`)
  return response.data
}

export async function testPersonalChannel(
  id: number,
  params?: { model?: string; endpoint_type?: string; stream?: boolean }
): Promise<PersonalChannelTestResult> {
  // The test result carries its own success flag for upstream failures, so the
  // shared interceptor must not turn a failed test into a request error.
  const response = await api.post(
    `/api/user/personal_channels/${id}/test`,
    null,
    {
      params,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  return response.data
}

export async function fetchPersonalModels(
  connection: { id: number } | { type: number; key: string; base_url: string }
): Promise<ApiResponse<string[]>> {
  const response = await api.post<ApiResponse<string[]>>(
    '/api/user/personal_channels/models',
    connection
  )
  return response.data
}
