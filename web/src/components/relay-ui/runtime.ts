/*
Copyright (C) 2023-2026 QuantumNous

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

For commercial licensing, please contact support@quantumnous.com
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
 * Loads the vendored Web Components once and keeps their label/locale config
 * in sync with the active i18n language. Safe under StrictMode and duplicate
 * imports because the vendor script guards `customElements.define`.
 */
export function useRelayUiRuntime(): void {
  const { t, i18n } = useTranslation()
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let cancelled = false
    void import('./vendor/relay.js').then(() => {
      if (!cancelled) setLoaded(true)
    })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    if (!loaded) return
    window.RelayUI?.configure({
      labels: getRelayUiLabels(t),
      locale: toIntlLocale(i18n.resolvedLanguage || i18n.language),
    })
  }, [loaded, t, i18n])
}
