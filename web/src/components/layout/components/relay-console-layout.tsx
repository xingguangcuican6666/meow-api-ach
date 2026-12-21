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
import { AnimatedOutlet } from '@/components/page-transition'
import { SkipToMain } from '@/components/skip-to-main'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { RelayConsoleProvider, useRelayConsole } from '@/context/relay-console-context'
import { LegalConsentDialog } from '@/features/legal/components/legal-consent-dialog'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { useTranslation } from 'react-i18next'

import { PendingBanBanner } from './pending-ban-banner'
import { RelayConsoleIndex } from './relay-console-index'
import { RelayRail } from './relay-rail'
import { RelayConsoleHeader } from './relay-console-header'

function RelayConsoleFrame() {
  const { t } = useTranslation()
  const { indexOpen, setIndexOpen } = useRelayConsole()

  return (
    <div className='flex min-h-svh' data-console='relay'>
      <SkipToMain />
      <RelayRail />
      <div className='flex min-w-0 flex-1 flex-col'>
        <RelayConsoleHeader />
        <PendingBanBanner />
        <LegalConsentDialog />
        <main id='content' tabIndex={-1} className='min-h-0 flex-1'>
          <AnimatedOutlet />
        </main>
      </div>

      <Sheet open={indexOpen} onOpenChange={setIndexOpen}>
        <SheetContent
          side='left'
          className='w-[min(24rem,92vw)] sm:max-w-md'
          aria-labelledby='relay-console-index-title'
        >
          <SheetTitle id='relay-console-index-title' className='sr-only'>
            {t('All pages')}
          </SheetTitle>
          <div className='min-h-0 flex-1 overflow-y-auto'>
            <RelayConsoleIndex />
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}

/**
 * Shell for the relay (experimental) console.
 *
 * The frame is a fixed 3.5rem shortcut rail on the left and one slim header
 * on top; everything else belongs to the page. The header carries the
 * breadcrumb, search and account actions, so there is no persistent sidebar.
 * The full route tree opens as an index sheet from the rail or the header.
 * Styling uses the shared theme tokens and the project's animate-ui
 * primitives only; the classic console never renders this component, and
 * switching consoles leaves relay pages mounted so form state and scroll
 * positions survive the round trip.
 */
export function RelayConsoleLayout() {
  return (
    <RelayConsoleProvider>
      <LayoutProvider>
        <SearchProvider>
          <RelayConsoleFrame />
        </SearchProvider>
      </LayoutProvider>
    </RelayConsoleProvider>
  )
}
