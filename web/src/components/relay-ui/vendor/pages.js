/* Relay UI · 页面骨架行为。跟随 relay.js 加载，挂到 window.RelayUI.pages。 */
;(() => {
  'use strict'
  const api = window.RelayUI || (window.RelayUI = {})

  const toArray = (list) => Array.prototype.slice.call(list || [])
  const tokens = (el) =>
    getComputedStyle(el).getPropertyValue('--rg-motion-standard').trim() ||
    '200ms'
  const isOpen = (el) => el.matches(':popover-open')
  const focusable =
    'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

  /* 菜单与浮层：在锚点旁打开，再用 fixed 定位校正到视口内。 */
  const openers = new WeakMap()

  function place(pop, anchor) {
    const rect = anchor.getBoundingClientRect()
    const top = rect.bottom + 4
    pop.style.top = top + 'px'
    pop.style.left = rect.left + 'px'
    pop.style.right = 'auto'
    pop.style.bottom = 'auto'
    const box = pop.getBoundingClientRect()
    const gap = 8
    let x = rect.left
    if (x + box.width > innerWidth - gap) x = rect.right - box.width
    x = Math.max(gap, Math.min(x, innerWidth - box.width - gap))
    let y = top
    if (y + box.height > innerHeight - gap) y = rect.top - box.height - 4
    y = Math.max(gap, y)
    pop.style.left = x + 'px'
    pop.style.top = y + 'px'
  }

  function bindPopup(pop) {
    if (!pop || pop.dataset.rgBound) return
    pop.dataset.rgBound = ''
    pop.addEventListener('toggle', (event) => {
      const anchor = openers.get(pop)
      if (event.newState === 'open') {
        if (anchor)
          pop.style.minWidth =
            Math.min(anchor.getBoundingClientRect().width, 288) + 'px'
        if ('anchorName' in pop.style) pop.style.positionAnchor = '--rg-a'
        else if (anchor) place(pop, anchor)
      } else {
        if (anchor && anchor.classList.contains('rg-menu-anchor'))
          anchor.setAttribute('aria-expanded', 'false')
        openers.delete(pop)
      }
    })
  }

  function openAt(trigger) {
    const id = trigger.getAttribute('aria-controls') || trigger.dataset.rgTarget
    const pop = id ? document.getElementById(id) : null
    if (!pop || !pop.hasAttribute('popover')) return
    bindPopup(pop)
    if (pop.matches(':popover-open')) {
      pop.hidePopover()
      trigger.setAttribute('aria-expanded', 'false')
      return
    }
    openers.set(pop, trigger)
    trigger.setAttribute('aria-expanded', 'true')
    pop.style.top = pop.style.left = pop.style.bottom = pop.style.right = 'auto'
    pop.showPopover()
    const first = pop.querySelector(focusable)
    if (first) first.focus({ preventScroll: true })
  }

  /* 工具栏里的 data-rg-target 也能打开浮层（不经过菜单容器）。 */
  function bindMenu(el) {
    if (!el || el.dataset.rgMenuBound) return
    el.dataset.rgMenuBound = ''
    el.addEventListener('click', (event) => {
      const trigger = event.target.closest('button[aria-controls]')
      if (!trigger || !el.contains(trigger)) return
      const pop = document.getElementById(trigger.getAttribute('aria-controls'))
      if (!pop || !pop.hasAttribute('popover')) return
      event.preventDefault()
      openAt(trigger)
    })
    el.addEventListener('keydown', (event) => {
      const items = toArray(el.querySelectorAll('.rg-menu-item:not(:disabled)'))
      if (!items.length) return
      const index = items.indexOf(document.activeElement)
      if (event.key === 'ArrowDown') {
        event.preventDefault()
        items[(index + 1) % items.length].focus()
      } else if (event.key === 'ArrowUp') {
        event.preventDefault()
        items[(index - 1 + items.length) % items.length].focus()
      } else if (event.key === 'Home') {
        event.preventDefault()
        items[0].focus()
      } else if (event.key === 'End') {
        event.preventDefault()
        items[items.length - 1].focus()
      } else if (event.key === 'Escape') {
        event.preventDefault()
        el.hidePopover()
        openers.get(el)?.focus()
      }
    })
    el.addEventListener('keydown', (event) => {
      if (
        event.key !== 'Enter' ||
        event.target.closest('.rg-menu-item, button, a')
      )
        return
      const items = toArray(el.querySelectorAll('.rg-menu-item:not(:disabled)'))
      if (items.length) {
        event.preventDefault()
        items[0].focus()
      }
    })
  }

  /* 菜单项被选中后关闭所属浮层；浮层里的按钮保持打开（如主题切换）。 */
  function bindMenuItems(root = document) {
    toArray(root.querySelectorAll('.rg-menu-item')).forEach((item) => {
      if (item.dataset.rgItemBound) return
      item.dataset.rgItemBound = ''
      item.addEventListener('click', () => {
        const menu = item.closest('.rg-menu[popover]')
        if (!menu || item.hasAttribute('data-keep-open')) return
        const opener = openers.get(menu)
        menu.hidePopover()
        if (opener) opener.focus()
      })
    })
  }

  /* 模态框：任何 [data-rg-open="id"] 打开对应 <dialog>，close 按钮与取消按钮关闭它。 */
  function bindDialog(dialog) {
    if (!dialog || dialog.dataset.rgBound) return
    dialog.dataset.rgBound = ''
    dialog.addEventListener('click', (event) => {
      if (event.target === dialog && dialog.matches('[data-dismissable]')) {
        const box = dialog.getBoundingClientRect()
        if (
          event.clientX < box.left ||
          event.clientX > box.right ||
          event.clientY < box.top ||
          event.clientY > box.bottom
        )
          dialog.close()
      }
      const closer = event.target.closest('[data-rg-close]')
      if (closer && dialog.contains(closer)) dialog.close()
    })
    dialog.addEventListener('close', () => {
      const back = dialog.__rgOpener
      dialog.__rgOpener = null
      if (back && back.isConnected) back.focus({ preventScroll: true })
    })
  }

  function openDialog(id, from) {
    const dialog = typeof id === 'string' ? document.getElementById(id) : id
    if (!dialog || !dialog.matches('dialog')) return null
    bindDialog(dialog)
    dialog.__rgOpener = from || document.activeElement
    dialog.showModal()
    const target =
      dialog.querySelector('[autofocus]') || dialog.querySelector(focusable)
    if (target) target.focus({ preventScroll: true })
    return dialog
  }

  /* 选项卡：WAI-ARIA tabs，自动激活，方向键循环。 */
  function bindTabs(group) {
    if (!group || group.dataset.rgBound) return
    group.dataset.rgBound = ''
    const tabs = toArray(group.querySelectorAll('[role="tab"]'))
    const panels = tabs
      .map((tab) => document.getElementById(tab.getAttribute('aria-controls')))
      .filter(Boolean)
    function select(tab, moveFocus) {
      tabs.forEach((item, i) => {
        const on = item === tab
        item.setAttribute('aria-selected', String(on))
        item.tabIndex = on ? 0 : -1
        const panel = panels[i]
        if (panel) {
          panel.hidden = !on
          panel.tabIndex = 0
        }
      })
      if (moveFocus) tab.focus()
    }
    group.addEventListener('click', (event) => {
      const tab = event.target.closest('[role="tab"]')
      if (tab) select(tab, false)
    })
    group.addEventListener('keydown', (event) => {
      const index = tabs.indexOf(document.activeElement)
      if (index < 0) return
      const rtl = getComputedStyle(group).direction === 'rtl'
      let next = null
      if (event.key === 'ArrowRight') next = tabs[(index + 1) % tabs.length]
      else if (event.key === 'ArrowLeft')
        next = tabs[(index - 1 + tabs.length) % tabs.length]
      else if (event.key === 'Home') next = tabs[0]
      else if (event.key === 'End') next = tabs[tabs.length - 1]
      if (!next) return
      event.preventDefault()
      select(
        rtl && event.key.startsWith('Arrow')
          ? tabs[
              (index + (event.key === 'ArrowRight' ? -1 : 1) + tabs.length) %
                tabs.length
            ]
          : next,
        true
      )
    })
  }

  /* 数据表格：各行复选框联动表头，半选状态由下拉列表的 indeterminate 表现。 */
  function bindDataGrid(grid) {
    if (!grid || grid.dataset.rgBound) return
    grid.dataset.rgBound = ''
    const master = grid.querySelector('[data-rg-select="all"]')
    const rows = toArray(grid.querySelectorAll('[data-rg-select="row"]'))
    const bar = grid.querySelector('[data-rg-selection]')
    const count = grid.querySelector('[data-rg-selected-count]')
    function sync() {
      const picked = rows.filter((box) => box.checked).length
      if (master) {
        master.checked = picked > 0 && picked === rows.length
        master.indeterminate = picked > 0 && picked < rows.length
      }
      if (bar) bar.hidden = picked === 0
      if (count) count.textContent = String(picked)
    }
    if (master)
      master.addEventListener('change', () =>
        rows.forEach((box) => {
          box.checked = master.checked
        })
      )
    rows.forEach((box) => box.addEventListener('change', sync))
    grid.addEventListener('click', (event) => {
      if (event.target.closest('[data-rg-clear]'))
        rows.forEach((box) => {
          box.checked = false
        })
      sync()
    })
    const sortButtons = toArray(grid.querySelectorAll('th[data-sort] button'))
    sortButtons.forEach((button) => {
      button.addEventListener('click', () => {
        const th = button.closest('th')
        const current = th.getAttribute('aria-sort')
        const next = current === 'ascending' ? 'descending' : 'ascending'
        toArray(grid.querySelectorAll('th[data-sort]')).forEach((cell) =>
          cell.setAttribute('aria-sort', 'none')
        )
        th.setAttribute('aria-sort', next)
        grid.dispatchEvent(
          new CustomEvent('rg-sort', {
            bubbles: true,
            detail: { key: th.dataset.sort, direction: next },
          })
        )
      })
    })
    sync()
  }

  /* 分页：点击页码只派发 rg-page 事件，翻页与取数交给业务层。 */
  function bindPagination(nav) {
    if (!nav || nav.dataset.rgBound) return
    nav.dataset.rgBound = ''
    nav.addEventListener('click', (event) => {
      const button = event.target.closest('[data-rg-page]')
      if (
        !button ||
        button.disabled ||
        button.getAttribute('aria-current') === 'page'
      )
        return
      nav.dispatchEvent(
        new CustomEvent('rg-page', {
          bubbles: true,
          detail: { page: Number(button.dataset.rgPage) },
        })
      )
    })
  }

  /* 主题切换：[data-rg-theme] 表示跟随本地存储；[data-rg-theme-current] 显示当前值。 */
  const themeButtons = () =>
    toArray(document.querySelectorAll('[data-rg-theme]'))
  function currentTheme() {
    return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'
  }
  function applyTheme(theme, persist) {
    document.documentElement.dataset.theme = theme
    themeButtons().forEach((button) => {
      const on = button.dataset.rgTheme === theme
      button.setAttribute('aria-pressed', String(on))
      if (
        button.hasAttribute('role') &&
        button.getAttribute('role') === 'menuitemradio'
      )
        button.setAttribute('aria-checked', String(on))
    })
    toArray(document.querySelectorAll('[data-rg-theme-current]')).forEach(
      (el) => {
        el.textContent = theme === 'dark' ? '深色' : '浅色'
      }
    )
    const icon = theme === 'dark' ? 'moon' : 'sun'
    toArray(document.querySelectorAll('[data-rg-theme-icon]')).forEach((el) => {
      el.replaceChildren(RelayUI.icon(icon))
    })
    if (persist !== false) {
      try {
        localStorage.setItem('rg-theme', theme)
      } catch {
        /* 存储不可用时只改当前页。 */
      }
    }
  }

  function init(root = document) {
    toArray(root.querySelectorAll?.('.rg-menu, .rg-popover') || []).forEach(
      bindPopup
    )
    toArray(root.querySelectorAll?.('[data-rg-menu]') || []).forEach(bindMenu)
    toArray(
      root.querySelectorAll?.('dialog.rg-dialog, dialog.rg-drawer') || []
    ).forEach(bindDialog)
    toArray(root.querySelectorAll?.("[role='tablist']") || []).forEach(bindTabs)
    toArray(root.querySelectorAll?.('[data-rg-grid]') || []).forEach(
      bindDataGrid
    )
    toArray(root.querySelectorAll?.('.rg-pagination') || []).forEach(
      bindPagination
    )
    bindMenuItems(root)
    themeButtons().forEach((button) => {
      button.addEventListener('click', (event) => {
        event.preventDefault()
        applyTheme(button.dataset.rgTheme)
        if (button.closest('[popover]'))
          button.closest('[popover]').hidePopover()
      })
    })
  }

  document.addEventListener('click', (event) => {
    const opener = event.target.closest('[data-rg-open]')
    if (opener) {
      event.preventDefault()
      openDialog(opener.dataset.rgOpen, opener)
      return
    }
    const menuTrigger = event.target.closest('[data-rg-target]')
    if (menuTrigger) {
      const pop = document.getElementById(menuTrigger.dataset.rgTarget)
      if (pop?.hasAttribute('popover')) {
        event.preventDefault()
        openAt(menuTrigger)
      }
    }
  })

  document.addEventListener(
    'toggle',
    (event) => {
      bindMenuItems(event.target)
    },
    true
  )

  try {
    const saved = localStorage.getItem('rg-theme')
    if (saved === 'dark' || saved === 'light')
      document.documentElement.dataset.theme = saved
  } catch {
    /* 忽略 */
  }

  if (document.readyState === 'loading')
    document.addEventListener('DOMContentLoaded', () => {
      init()
      applyTheme(currentTheme(), false)
    })
  else {
    init()
    applyTheme(currentTheme(), false)
  }

  Object.assign(api, {
    pages: Object.freeze({ init, openDialog, open: openAt, applyTheme }),
  })
})()
