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
import type { TFunction } from 'i18next'

import type { RelayUiLabels } from './types'

/**
 * User-facing strings owned by the relay-ui Web Components.
 *
 * The vendored script ships English defaults and receives these translated
 * values through `RelayUI.configure()`, so project i18n stays authoritative.
 * Entries with placeholders (`{from}`, `{label}`, ...) are filled in by the
 * vendored script, not by i18next interpolation.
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
    copyFailedHint: t('Copy failed, select the text manually'),
    copyFailed: t('Failed to copy'),
    quotaLabel: t('Token quota'),
    quotaUnit: t('tokens'),
    noLimit: t('No limit set'),
    healthy: t('Available'),
    degraded: t('High latency'),
    offline: t('Offline'),
    unknown: t('Not tested'),
    unnamedChannel: t('Unnamed channel'),
    copyCode: t('Copy code'),
    codeLanguage: t('CODE'),
    perPage: t('Per page'),
    previousPage: t('Previous page'),
    nextPage: t('Next page'),
    pageRange: t('{from}–{to} / {total} total'),
    pageEmpty: t('0 total'),
    pagination: t('Pagination'),
    paginationFor: t('{label} pagination'),
    searchRecords: t('Search records'),
    sortBy: t('Sort by {column}'),
    selectAllRows: t('Select all rows on this page'),
    selectRow: t('Select row'),
    selectRowNamed: t('Select {name}'),
    dataTable: t('Data table'),
    tableScrollable: t('{label}, scrolls horizontally'),
    loading: t('Loading...'),
    loadFailed: t('Failed to load'),
    retry: t('Retry'),
    noMatches: t('No matching records'),
    noRecords: t('No records'),
    selectedCount: t('{count} selected'),
    tabs: t('Tabs'),
    closeNotification: t('Close notification'),
    invalidFormat: t('Check the input format'),
    fieldRequired: t('Fill in this field'),
    rangeUnder: t('Must be at least {value}'),
    rangeOver: t('Must be at most {value}'),
  }
}
