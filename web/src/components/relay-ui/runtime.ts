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
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import { getRelayUiLabels } from './labels'

export const RELAY_UI_TAGS = {
  model: 'rg-model',
  key: 'rg-key',
  quota: 'rg-quota',
  channel: 'rg-channel',
  code: 'rg-code',
} as const

export type RelayUiTag = (typeof RELAY_UI_TAGS)[keyof typeof RELAY_UI_TAGS]
export type RelayUiAttributes = Record<
  string,
  string | number | boolean | undefined
>

/**
 * Loads the vendored Web Components and keeps their label/locale config in
 * sync with the active i18n language. The script is imported before the console
 * switch state settles, so the first `relay` render already has configured
 * components. Safe under StrictMode and duplicate imports because the vendor
 * script guards `customElements.define` and configure() only replaces data.
 *
 * Once a console mode is given, the sync only runs in the relay console: the
 * classic console does not use these components, and the vendored tokens are
 * scoped to `data-theme`, which only the relay console sets.
 */
export function useRelayUiRuntime(active = true): void {
  const { t, i18n } = useTranslation()
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    if (!active || loaded) return
    let cancelled = false
    void import('./vendor/relay.js').then(() => {
      if (!cancelled) setLoaded(true)
    })
    return () => {
      cancelled = true
    }
  }, [active, loaded])

  useEffect(() => {
    if (!loaded || !active) return
    window.RelayUI?.configure({
      labels: getRelayUiLabels(t),
      locale: toIntlLocale(i18n.resolvedLanguage || i18n.language),
    })
  }, [loaded, active, t, i18n])
}
