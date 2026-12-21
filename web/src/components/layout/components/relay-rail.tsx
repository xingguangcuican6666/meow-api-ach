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
import {
  Highlight,
  HighlightItem,
} from '@animate-ui/react/primitives/effects/highlight'
import { Link, useLocation } from '@tanstack/react-router'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useSidebarView } from '@/hooks/use-sidebar-view'

import { normalizeHref } from '../lib/url-utils'
import type { NavItem } from '../types'
import { RelayIndexTrigger } from './relay-console-index'

/**
 * A rail destination: the first direct link of each root nav group.
 * Groups whose only entries are collapsible (Chat) fall back to their first
 * sub-item so every visible group keeps an entry point.
 */
type RailTarget = {
  key: string
  title: string
  url: string
  icon?: React.ElementType
  /** First path segment shared by every link in the group. */
  segment: string
}

function normalizeSegments(item: NavItem): string[] {
  if (item.type === 'chat-presets') return ['/chat']
  if (item.items) return item.items.map((sub) => String(sub.url))
  return [String(item.url)]
}

function firstTargetOf(item: NavItem | undefined): RailTarget | null {
  if (!item || item.type === 'chat-presets') return null
  if (item.items) {
    const sub = item.items[0]
    if (!sub) return null
    return {
      key: `${item.title}-${sub.title}`,
      title: item.title,
      url: String(sub.url),
      icon: item.icon,
      segment: String(sub.url).split('/')[1] ?? '',
    }
  }
  return {
    key: `${item.title}-${item.url}`,
    title: item.title,
    url: String(item.url),
    icon: item.icon,
    segment: String(item.url).split('/')[1] ?? '',
  }
}

/**
 * Vertical rail for the relay console.
 *
 * It is a *shortcut strip*, not a navigation tree: one icon per visible root
 * group (Chat, General, Personal, Admin), with the active group highlighted.
 * Choosing a shortcut goes to that group's first page; the full tree is the
 * index overlay. The rail collapses to icons on narrow screens.
 */
export function RelayRail() {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const { navGroups } = useSidebarView()
  const active = normalizeHref(pathname)

  const targets = useMemo(() => {
    const resolved: RailTarget[] = []
    for (const group of navGroups) {
      const target = firstTargetOf(group.items[0])
      if (!target) continue
      const segments = new Set(
        group.items.flatMap((item) =>
          normalizeSegments(item).map((url) => String(url).split('/')[1] ?? '')
        )
      )
      if (segments.size === 1) target.segment = [...segments][0]
      resolved.push({ ...target, key: group.id ?? target.key })
    }
    return resolved
  }, [navGroups])

  const activeSegment = active.split('/')[1] ?? ''
  const activeKey =
    targets.find((target) => target.segment === activeSegment)?.key ?? null

  // Re-measure the sliding indicator after the group set changes: the bounds
  // are relative to the container, so a midnight language switch or a role
  // change that adds a group would otherwise leave it at the old offset.
  const [layoutKey, setLayoutKey] = useState(0)
  useEffect(() => {
    setLayoutKey((key) => key + 1)
  }, [activeKey, targets.length])

  return (
    <TooltipProvider delay={200}>
      <nav
        aria-label={t('Primary')}
        className='bg-card flex w-14 shrink-0 flex-col items-center gap-1 border-r py-3'
      >
        <RelayIndexTrigger />
        <span className='bg-border my-1 h-px w-6' aria-hidden='true' />
        <Highlight
          as='ul'
          key={layoutKey}
          value={activeKey}
          mode='parent'
          controlledItems
          className='bg-primary'
          containerClassName='flex flex-col items-center gap-1'
        >
          {targets.map((target) => (
            <li key={target.key} className='relative'>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <HighlightItem
                      asChild
                      id={target.key}
                      click={false}
                      activeClassName='bg-primary rounded-md'
                      aria-current={
                        activeKey === target.key ? 'page' : undefined
                      }
                    >
                      <Link
                        to={target.url}
                        className='text-muted-foreground hover:text-foreground aria-[current=page]:text-primary-foreground relative z-[1] flex size-9 items-center justify-center rounded-md'
                      >
                        {target.icon && (
                          <target.icon
                            className='size-[1.1rem]'
                            aria-hidden='true'
                          />
                        )}
                        <span className='sr-only'>{target.title}</span>
                      </Link>
                    </HighlightItem>
                  }
                />
                <TooltipContent side='right'>{target.title}</TooltipContent>
              </Tooltip>
            </li>
          ))}
        </Highlight>
      </nav>
    </TooltipProvider>
  )
}
