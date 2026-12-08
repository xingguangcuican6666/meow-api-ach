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
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { ConsoleShell } from '@/components/console-shell'
import {
  ConsoleModeProvider,
  useConsoleMode,
} from '@/context/console-mode-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { CONSOLE_MODE_STORAGE_KEY, readConsoleMode } from '@/lib/console-mode'

function ModeControls() {
  const { mode, isRelay, setMode, toggleMode } = useConsoleMode()

  return (
    <>
      <output aria-label='Console mode'>{mode}</output>
      <output aria-label='Is relay'>{String(isRelay)}</output>
      <button type='button' onClick={toggleMode}>
        Toggle
      </button>
      <button type='button' onClick={() => setMode('relay')}>
        Relay
      </button>
      <SearchInput />
      <ConsoleShell>
        <button type='button'>Page action</button>
      </ConsoleShell>
    </>
  )
}

// A controlled field whose value must survive a console switch: both consoles
// render the same route tree, so switching must not remount the page.
function SearchInput() {
  const [value, setValue] = useState('')
  return (
    <input
      aria-label='Search'
      value={value}
      onChange={(event) => setValue(event.target.value)}
    />
  )
}

function Fixture() {
  return (
    <ThemeProvider>
      <ConsoleModeProvider>
        <ModeControls />
      </ConsoleModeProvider>
    </ThemeProvider>
  )
}

function restoreDocumentState() {
  document.documentElement.classList.remove('light', 'dark')
  delete document.documentElement.dataset.ui
  delete document.documentElement.dataset.theme
  delete document.body.dataset.ui
}

beforeEach(() => {
  localStorage.clear()
  restoreDocumentState()
})

afterEach(() => {
  cleanup()
  localStorage.clear()
  restoreDocumentState()
})

describe('console mode', () => {
  it('defaults to the classic console and does not persist the default', () => {
    render(<Fixture />)

    expect(screen.getByLabelText('Console mode')).toHaveTextContent('classic')
    expect(screen.getByLabelText('Is relay')).toHaveTextContent('false')
    expect(document.documentElement.dataset.ui).toBe('classic')
    expect(document.body.dataset.ui).toBe('classic')
    expect(document.documentElement).not.toHaveAttribute('data-theme')
    expect(localStorage.getItem(CONSOLE_MODE_STORAGE_KEY)).toBeNull()
  })

  it('switches to relay mode and remembers the choice for the next visit', async () => {
    const user = userEvent.setup()
    const first = render(<Fixture />)

    await user.click(screen.getByRole('button', { name: 'Toggle' }))

    expect(screen.getByLabelText('Is relay')).toHaveTextContent('true')
    expect(document.documentElement.dataset.ui).toBe('relay')
    expect(localStorage.getItem(CONSOLE_MODE_STORAGE_KEY)).toBe('relay')
    // Relay mode mirrors the resolved theme so the vendored tokens can select.
    expect(document.documentElement.dataset.theme).toBe('light')

    first.unmount()
    render(<Fixture />)

    expect(screen.getByLabelText('Console mode')).toHaveTextContent('relay')
    expect(document.documentElement.dataset.ui).toBe('relay')
  })

  it('returns to classic mode, clearing the stored preference', async () => {
    localStorage.setItem(CONSOLE_MODE_STORAGE_KEY, 'relay')
    const user = userEvent.setup()

    render(<Fixture />)
    expect(readConsoleMode()).toBe('relay')

    await user.click(screen.getByRole('button', { name: 'Toggle' }))

    expect(screen.getByLabelText('Console mode')).toHaveTextContent('classic')
    expect(document.documentElement).not.toHaveAttribute('data-theme')
    expect(localStorage.getItem(CONSOLE_MODE_STORAGE_KEY)).toBeNull()
  })

  it('ignores unknown stored values and falls back to classic', () => {
    localStorage.setItem(CONSOLE_MODE_STORAGE_KEY, 'neon')

    render(<Fixture />)

    expect(screen.getByLabelText('Console mode')).toHaveTextContent('classic')
  })

  it('toggles the console with Ctrl+Shift+C and leaves plain C alone', async () => {
    const user = userEvent.setup()

    render(<Fixture />)

    await user.keyboard('c')
    expect(screen.getByLabelText('Console mode')).toHaveTextContent('classic')

    await user.keyboard('{Control>}{Shift>}C{/Shift}{/Control}')
    expect(screen.getByLabelText('Console mode')).toHaveTextContent('relay')
    expect(localStorage.getItem(CONSOLE_MODE_STORAGE_KEY)).toBe('relay')

    await user.keyboard('{Meta>}{Shift>}C{/Shift}{/Meta}')
    expect(screen.getByLabelText('Console mode')).toHaveTextContent('classic')
    expect(localStorage.getItem(CONSOLE_MODE_STORAGE_KEY)).toBeNull()
  })

  it('keeps the same page frame and route content mounted across the switch', async () => {
    const user = userEvent.setup()

    const view = render(<Fixture />)
    await user.type(screen.getByLabelText('Search'), 'gpt-5')

    const classicFrame = view.container.querySelector('[data-console]')
    expect(classicFrame).toHaveAttribute('data-console', 'classic')
    expect(screen.getByRole('button', { name: 'Page action' })).toBeVisible()

    await user.keyboard('{Control>}{Shift>}C{/Shift}{/Control}')

    expect(view.container.querySelector('[data-console]')).toHaveAttribute(
      'data-console',
      'relay'
    )
    expect(screen.getByRole('button', { name: 'Page action' })).toBeVisible()
    // Same route instance, not a remount: typed state survives the switch.
    expect(screen.getByLabelText('Search')).toHaveValue('gpt-5')
  })
})
