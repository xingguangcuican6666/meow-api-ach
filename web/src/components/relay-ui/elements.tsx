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
import { useEffect, useRef } from 'react'

import {
  RELAY_UI_TAGS,
  useRelayUiRuntime,
  type RelayUiAttributes,
  type RelayUiTag,
} from './runtime'

function syncAttributes(node: HTMLElement, attributes: RelayUiAttributes) {
  for (const [name, value] of Object.entries(attributes)) {
    if (value === undefined || value === false || value === '') {
      node.removeAttribute(name)
    } else {
      node.setAttribute(name, value === true ? '' : String(value))
    }
  }
}

/**
 * Renders one of the vendored custom elements. React treats unknown tags as
 * raw elements, so the hook creates the element node itself and syncs
 * attributes imperatively — numeric and reused names like `value` must stay
 * attributes rather than React props.
 */
function useRelayCustomElement(tag: RelayUiTag, attributes: RelayUiAttributes) {
  const containerRef = useRef<HTMLSpanElement>(null)
  useRelayUiRuntime()

  useEffect(() => {
    const container = containerRef.current
    if (!container) return
    const existing = container.firstElementChild
    if (existing instanceof HTMLElement && existing.localName === tag) {
      syncAttributes(existing, attributes)
      return
    }
    const node = document.createElement(tag)
    syncAttributes(node, attributes)
    container.replaceChildren(node)
  }, [tag, attributes])

  return containerRef
}

export type RelayModelKind = 'chat' | 'embedding' | 'vision'

export type RelayModelProps = {
  model?: string
  kind?: RelayModelKind
  provider?: string
}

export type RelayKeyProps = {
  /** Full key. Only pass this when the caller already allows showing it. */
  value?: string
  /** Last characters to display while the key stays masked. */
  suffix?: string
}

export type RelayQuotaProps = {
  used: number
  /** Zero or omitted means no upper bound. */
  limit?: number
  label?: string
  unit?: string
}

export type RelayChannelStatus = 'healthy' | 'degraded' | 'offline' | 'unknown'

export type RelayChannelProps = {
  name?: string
  status?: RelayChannelStatus
  /** Milliseconds; only rendered for healthy and degraded channels. */
  latency?: number
}

export type RelayCodeProps = {
  language?: string
  code: string
}

export function RelayModel(props: RelayModelProps) {
  const ref = useRelayCustomElement(RELAY_UI_TAGS.model, {
    model: props.model,
    kind: props.kind,
    provider: props.provider,
  })
  return <span ref={ref} className='rg-host inline-flex max-w-full min-w-0' />
}

export function RelayKey(props: RelayKeyProps) {
  const ref = useRelayCustomElement(RELAY_UI_TAGS.key, {
    value: props.value,
    suffix: props.suffix,
  })
  return <span ref={ref} className='rg-host inline-flex max-w-full min-w-0' />
}

export function RelayQuota(props: RelayQuotaProps) {
  const ref = useRelayCustomElement(RELAY_UI_TAGS.quota, {
    used: props.used,
    limit: props.limit,
    label: props.label,
    unit: props.unit,
  })
  return <span ref={ref} className='rg-host block w-full min-w-0' />
}

export function RelayChannel(props: RelayChannelProps) {
  const ref = useRelayCustomElement(RELAY_UI_TAGS.channel, {
    name: props.name,
    status: props.status,
    latency: props.latency,
  })
  return <span ref={ref} className='rg-host block min-w-0' />
}

export function RelayCode(props: RelayCodeProps) {
  const ref = useRelayCustomElement(RELAY_UI_TAGS.code, {
    language: props.language,
  })

  useEffect(() => {
    const node = ref.current?.firstElementChild
    if (!node) return
    ;(node as HTMLElement & { value?: string }).value = props.code
  }, [ref, props.code])

  return <span ref={ref} className='rg-host block min-w-0' />
}
