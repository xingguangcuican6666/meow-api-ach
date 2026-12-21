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
import { Fade } from '@animate-ui/react/primitives/effects/fade'
import {
  Highlight,
  HighlightItem,
} from '@animate-ui/react/primitives/effects/highlight'
import { Link, useLocation } from '@tanstack/react-router'
import { ChevronLeft, Menu } from 'lucide-react'
import { useEffect, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useRelayConsole } from '@/context/relay-console-context'
import { useSidebarView } from '@/hooks/use-sidebar-view'

import { normalizeHref } from '../lib/url-utils'
import type { NavItem } from '../types'

/** One flattened destination: a link, or a sub-item under a collapsible. */
type IndexEntry = {
  key: string
  title: string
  url: string
  parentTitle?: string
  icon?: React.ElementType
}

function flattenNavItems(items: NavItem[]): IndexEntry[] {
  const entries: IndexEntry[] = []
  for (const item of items) {
    // Chat presets load from the backend; the overlay keeps the static tree
    // only, so the preset entry itself is skipped here.
    if (item.type === 'chat-presets') continue
    const icon = item.icon
    if ('items' in item && item.items) {
      for (const sub of item.items) {
        entries.push({
          key: `${item.title}-${sub.title}`,
          title: sub.title,
          parentTitle: item.title,
          url: String(sub.url),
          icon: sub.icon ?? icon,
        })
      }
      continue
    }
    entries.push({
      key: `${item.title}-${item.url}`,
      title: item.title,
      url: String(item.url),
      icon,
    })
  }
  return entries
}

/**
 * Full route tree as a numbered index.
 *
 * The relay console has no persistent sidebar, so this sheet is the primary
 * pointer path to every page. Groups keep the existing nav structure; the
 * item order mirrors the side navigation, so pages stay where users expect
 * them.
 */
export function RelayConsoleIndex() {
  const { t } = useTranslation()
  const { key, view, navGroups } = useSidebarView()
  const location = useLocation()
  const activePath = normalizeHref(location.pathname)
  const panelRef = useRef<HTMLDivElement>(null)

  const groups = useMemo(
    () =>
      navGroups.map((group) => ({
        ...group,
        entries: flattenNavItems(group.items),
      })),
    [navGroups]
  )

  // Focus the panel when it opens so Escape and arrow-less keyboard users
  // land inside the overlay instead of the page underneath.
  useEffect(() => {
    panelRef.current?.focus()
  }, [key])

  return (
    <div
      ref={panelRef}
      tabIndex={-1}
      role='region'
      aria-label={t('All pages')}
      className='flex flex-col gap-6 p-4 outline-none'
    >
      {view?.parent && (
        <Link
          to={view.parent.to}
          className='text-muted-foreground hover:text-foreground focus-visible:ring-ring -ml-1 inline-flex w-fit items-center gap-1 rounded-md px-1 py-0.5 text-xs transition-colors focus-visible:ring-2 focus-visible:outline-none'
        >
          <ChevronLeft className='size-3.5' aria-hidden='true' />
          {t(view.parent.label)}
        </Link>
      )}
      {groups.map((group, groupIndex) => {
        const groupActive =
          group.entries.find((entry) => normalizeHref(entry.url) === activePath)
            ?.key ?? null
        return (
          <Fade key={group.id ?? group.title} delay={groupIndex * 30}>
            <section>
              <h2
                id={`relay-index-${groupIndex}`}
                className='text-muted-foreground font-mono text-[0.7rem] tracking-[0.16em] uppercase'
              >
                {group.title}
              </h2>
              <Highlight
                as='ul'
                mode='parent'
                controlledItems
                hover
                value={groupActive}
                containerClassName='mt-2 flex flex-col gap-0.5'
                className='bg-accent rounded-md'
              >
                {group.entries.map((entry) => {
                  const active = activePath === normalizeHref(entry.url)
                  return (
                    <li key={entry.key} className='relative'>
                      <HighlightItem
                        asChild
                        id={entry.key}
                        click={false}
                        activeClassName='bg-accent rounded-md'
                      >
                        <Link
                          to={entry.url}
                          aria-current={active ? 'page' : undefined}
                          className='text-muted-foreground hover:text-foreground focus-visible:ring-ring aria-[current=page]:text-foreground relative z-[1] flex items-center gap-2 rounded-md px-2 py-1.5 text-sm focus-visible:ring-2 focus-visible:outline-none aria-[current=page]:font-medium'
                        >
                          {entry.icon && (
                            <entry.icon
                              className='size-4 shrink-0 opacity-70'
                              aria-hidden='true'
                            />
                          )}
                          <span className='min-w-0 truncate'>
                            {entry.parentTitle && (
                              <span className='text-muted-foreground'>
                                {entry.parentTitle} /{' '}
                              </span>
                            )}
                            {entry.title}
                          </span>
                        </Link>
                      </HighlightItem>
                    </li>
                  )
                })}
              </Highlight>
            </section>
          </Fade>
        )
      })}
    </div>
  )
}

/**
 * Opens the full-page index overlay. Rendered in both the shortcut rail and
 * the header so the complete route tree is one click away from either edge;
 * labelled so the control is reachable by keyboard and screen readers.
 */
export function RelayIndexTrigger() {
  const { t } = useTranslation()
  const { setIndexOpen } = useRelayConsole()
  return (
    <Button
      variant='ghost'
      size='icon'
      className='text-muted-foreground hover:text-foreground size-9'
      aria-label={t('All pages')}
      title={t('All pages')}
      onClick={() => setIndexOpen(true)}
    >
      <Menu className='size-4' aria-hidden='true' />
    </Button>
  )
}
