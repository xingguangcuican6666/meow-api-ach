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
import { readThemePreference, writeThemePreference } from './theme-storage'

export const CONSOLE_MODE_STORAGE_KEY = 'newapi:ui:v1:console-mode'

export const CONSOLE_MODES = ['classic', 'relay'] as const

export type ConsoleMode = (typeof CONSOLE_MODES)[number]

const CONSOLE_MODE_VALUES = new Set<ConsoleMode>(CONSOLE_MODES)

export function readConsoleMode(): ConsoleMode {
  return readThemePreference<ConsoleMode>(
    CONSOLE_MODE_STORAGE_KEY,
    CONSOLE_MODE_VALUES,
    'classic'
  )
}

export function writeConsoleMode(mode: ConsoleMode): void {
  writeThemePreference(
    CONSOLE_MODE_STORAGE_KEY,
    mode === 'classic' ? null : mode
  )
}

export function applyConsoleMode(mode: ConsoleMode): void {
  if (typeof document === 'undefined') return
  document.body.dataset.ui = mode
}
