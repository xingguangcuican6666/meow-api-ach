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
/**
 * Type surface for the vendored relay-ui script. The script has no module
 * exports; importing it registers the custom elements and installs
 * `window.RelayUI`.
 */

export interface RelayUiConfigureOptions {
  labels?: Record<string, string>
  locale?: string
}

export interface RelayUiRuntime {
  version: string
  icon: (name: string) => SVGElement
  copyText: (value: string) => Promise<boolean>
  toast: (
    message: string,
    options?: {
      tone?: 'info' | 'success' | 'warning' | 'danger'
      timeout?: number
    }
  ) => () => void
  configure: (options: RelayUiConfigureOptions) => void
  label: (key: string, values?: Record<string, string | number>) => string
}

declare global {
  interface Window {
    RelayUI?: RelayUiRuntime
  }
}

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'rg-table': React.DetailedHTMLProps<
        React.HTMLAttributes<HTMLElement>,
        HTMLElement
      > & {
        label?: string
        'page-size'?: string
        sizes?: string
        searchable?: boolean
        selectable?: boolean
        state?: 'ready' | 'loading' | 'error'
      }
    }
  }
}
