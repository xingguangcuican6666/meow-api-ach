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

import { createFileRoute, redirect } from '@tanstack/react-router'

import { OAuthApps } from '@/features/oauth-apps'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

export const Route = createFileRoute('/_authenticated/oauth-apps/')({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()

    // Admins/root manage every application. A common user reaches this page
    // when an admin granted the per-user permission, or when the global
    // oauth_server.allow_user_registration switch is on; the server reports
    // that OR through can_create_oauth_app and enforces it on create.
    const role = auth.user?.role ?? ROLE.GUEST
    if (role < ROLE.ADMIN && !auth.user?.can_create_oauth_app) {
      throw redirect({
        to: '/403',
      })
    }
  },
  component: OAuthApps,
})
