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
  ScrollProgress,
  ScrollProgressProvider,
} from '@animate-ui/react/primitives/scroll-progress'
import { Link, useLocation } from '@tanstack/react-router'
import { ChevronDown, ChevronRight, Search as SearchIcon } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { NotificationPopover } from '@/components/notification-popover'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useSearch } from '@/context/search-provider'
import { SystemUpdateAction } from '@/features/system-update/system-update-action'
import { useNotifications } from '@/hooks/use-notifications'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'

import { normalizeHref } from '../lib/url-utils'
import type { NavGroup } from '../types'
import { RelayIndexTrigger } from './relay-console-index'

type Crumb = {
  key: string
  title: string
}

/**
 * Resolve the breadcrumb trail from the same navigation data the command
 * palette uses, so labels and visibility rules stay in one place:
 * `Group / Page` for a link, and `Group / Parent / Page` when the active
 * route is a sub-item of a collapsible entry.
 */
function buildTrail(groups: NavGroup[], pathname: string): Crumb[] {
  const active = normalizeHref(pathname)

  for (const group of groups) {
    for (const item of group.items) {
      if (item.type === 'chat-presets') {
        if (active.startsWith('/chat')) {
          return [
            { key: group.title, title: group.title },
            { key: item.title, title: item.title },
          ]
        }
        continue
      }
      if (item.items) {
        const sub = item.items.find(
          (entry) => normalizeHref(String(entry.url)) === active
        )
        if (sub) {
          return [
            { key: group.title, title: group.title },
            { key: item.title, title: item.title },
            { key: `${item.title}-${sub.title}`, title: sub.title },
          ]
        }
        continue
      }
      if (normalizeHref(String(item.url)) === active) {
        return [
          { key: group.title, title: group.title },
          { key: `${item.title}-${item.url}`, title: item.title },
        ]
      }
    }
  }

  return []
}

/**
 * Header for the relay console.
 *
 * It replaces the classic top bar with three zones: the product mark, the
 * current location (a breadcrumb trail plus a group switcher), and the global
 * actions (search, index, notifications, language, profile). Page titles stay
 * in the page itself, so the header stays one row tall.
 */
export function RelayConsoleHeader() {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const { setOpen } = useSearch()
  const { logo } = useSystemConfig()
  const { status } = useStatus()
  const { navGroups } = useSidebarView()
  const notifications = useNotifications()

  const trail = useMemo(
    () => buildTrail(navGroups, pathname),
    [navGroups, pathname]
  )

  const name = status?.system_name || 'New API'

  return (
    <header className='bg-background/95 supports-backdrop-filter:bg-background/70 sticky top-0 z-30 border-b backdrop-blur'>
      <div className='flex h-14 items-center gap-3 px-4'>
        <Link
          to='/'
          aria-label={t('Go to home')}
          className='flex min-w-0 items-center gap-2'
        >
          <img
            src={logo}
            alt=''
            aria-hidden='true'
            className='size-7 rounded'
          />
          <span className='hidden truncate text-sm font-medium sm:block'>
            {name}
          </span>
        </Link>

        <span className='bg-border h-5 w-px shrink-0' aria-hidden='true' />

        <nav
          aria-label={t('Breadcrumb')}
          className='flex min-w-0 flex-1 items-center gap-1 text-sm'
        >
          {trail.map((crumb, index) => {
            const isLast = index === trail.length - 1
            return (
              <span key={crumb.key} className='flex min-w-0 items-center gap-1'>
                {index > 0 && (
                  <ChevronRight
                    className='text-muted-foreground size-3.5 shrink-0'
                    aria-hidden='true'
                  />
                )}
                <span
                  className={
                    isLast
                      ? 'truncate font-medium'
                      : 'text-muted-foreground truncate'
                  }
                  aria-current={isLast ? 'page' : undefined}
                >
                  {crumb.title}
                </span>
              </span>
            )
          })}
        </nav>

        <div className='flex shrink-0 items-center gap-1'>
          <Button
            variant='outline'
            className='text-muted-foreground h-8 w-8 justify-center p-0 sm:w-52 sm:justify-start sm:px-3'
            onClick={() => setOpen(true)}
            aria-keyshortcuts='Control+K'
            aria-label={t('Search')}
          >
            <SearchIcon className='size-4' aria-hidden='true' />
            <span className='hidden sm:inline'>{t('Search')}</span>
            <kbd className='bg-muted ml-auto hidden rounded px-1 font-mono text-[0.65rem] sm:inline'>
              ⌘K
            </kbd>
          </Button>
          <RelayIndexTrigger />
          <NotificationPopover
            open={notifications.popoverOpen}
            onOpenChange={notifications.setPopoverOpen}
            unreadCount={notifications.unreadCount}
            activeTab={notifications.activeTab}
            onTabChange={notifications.setActiveTab}
            notice={notifications.notice}
            announcements={notifications.announcements}
            loading={notifications.loading}
          />
          <GroupSwitcher />
          <span className='hidden items-center gap-1 md:flex'>
            <SystemUpdateAction presentation='version' />
            <LanguageSwitcher />
          </span>
          <ProfileDropdown />
        </div>
      </div>

      {/* Reading progress for the page scrolls under the fixed header. A
          hairline keeps it informative without adding a second chrome bar. */}
      <ScrollProgressProvider global>
        <ScrollProgress
          mode='width'
          aria-hidden='true'
          className='bg-primary/70 absolute inset-x-0 bottom-0 h-px origin-left'
        />
      </ScrollProgressProvider>
    </header>
  )
}

/**
 * Compact group switcher: the full navigation tree stays available on large
 * screens through the classic sidebar, so the relay header only needs a quick
 * way to jump between root groups on smaller layouts.
 */
function GroupSwitcher() {
  const { t } = useTranslation()
  const { navGroups } = useSidebarView()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant='ghost'
            size='icon'
            className='md:hidden'
            aria-label={t('All pages')}
          />
        }
      >
        <ChevronDown className='size-4' aria-hidden='true' />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align='end'
        className='max-h-80 w-56 overflow-y-auto'
      >
        {navGroups.map((group) => (
          <div key={group.id ?? group.title}>
            <DropdownMenuLabel>{group.title}</DropdownMenuLabel>
            {group.items.map((item) => {
              if (item.type === 'chat-presets' || !('url' in item)) {
                return null
              }
              return (
                <DropdownMenuItem
                  key={`${item.title}-${item.url}`}
                  render={<Link to={String(item.url)} />}
                >
                  {item.icon && (
                    <item.icon className='size-4' aria-hidden='true' />
                  )}
                  {item.title}
                </DropdownMenuItem>
              )
            })}
            <DropdownMenuSeparator />
          </div>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
