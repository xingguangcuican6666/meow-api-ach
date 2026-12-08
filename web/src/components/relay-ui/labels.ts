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
import type { TFunction } from 'i18next'

import type { RelayUiLabels } from './types'

/**
 * User-facing strings owned by the relay-ui Web Components.
 *
 * The vendored script ships English defaults and receives these translated
 * values through `RelayUI.configure()`, so project i18n stays authoritative.
 */
export function getRelayUiLabels(t: TFunction): RelayUiLabels {
  return {
    chat: t('Chat model'),
    embedding: t('Embedding model'),
    vision: t('Vision model'),
    model: t('Model'),
    noModel: t('No model selected'),
    noKey: t('API key not configured'),
    showKey: t('Show API key'),
    hideKey: t('Hide API key'),
    copyKey: t('Copy API key'),
    copied: t('Copied!'),
    copyFailed: t('Failed to copy'),
    quotaLabel: t('Token quota'),
    noLimit: t('No limit set'),
    healthy: t('Available'),
    degraded: t('High latency'),
    offline: t('Offline'),
    unknown: t('Not tested'),
    unnamedChannel: t('Unnamed channel'),
    copyCode: t('Copy code'),
    codeLanguage: t('CODE'),
  }
}
