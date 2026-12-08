/*
relay-ui 0.3.0 — Web Components and native controls for an AI gateway console.

Vendored from the "relay-ui-0.3.0" package supplied by the project owner.
Files: tokens.css, relay.css, advanced.css, relay.js.

Modifications are limited to making user-facing strings and number/collation
locale injectable through RelayUI.configure(), so the host project i18n and
locale-aware formatting stay authoritative. Visual styles and component
behavior are unchanged. The host must call configure() before components
render their labels; English defaults apply until then.
*/
;(() => {
  'use strict'
  if (window.RelayUI?.version === '0.3.0') return
  // Host-provided labels and locale. The host injects translated strings through
  // RelayUI.configure(); these English defaults only apply before the first call.
  const defaultLabels = {
    copied: 'Copied!',
    copyFailedHint: 'Copy failed, select the text manually',
    chat: 'Chat model',
    embedding: 'Embedding model',
    vision: 'Vision model',
    noModel: 'No model selected',
    noKey: 'API key not configured',
    showKey: 'Show API key',
    hideKey: 'Hide API key',
    copyKey: 'Copy API key',
    quotaLabel: 'Token quota',
    quotaUnit: 'tokens',
    noLimit: 'No limit set',
    healthy: 'Available',
    degraded: 'High latency',
    offline: 'Offline',
    unknown: 'Not tested',
    unnamedChannel: 'Unnamed channel',
    codeLanguage: 'CODE',
    copyCode: 'Copy code',
    perPage: 'Per page',
    previousPage: 'Previous page',
    nextPage: 'Next page',
    pageRange: '{from}\u2013{to} / {total} total',
    pageEmpty: '0 total',
    pagination: 'Pagination',
    paginationFor: '{label} pagination',
    searchRecords: 'Search records',
    sortBy: 'Sort by {column}',
    selectAllRows: 'Select all rows on this page',
    selectRow: 'Select row',
    selectRowNamed: 'Select {name}',
    dataTable: 'Data table',
    tableScrollable: '{label}, scrolls horizontally',
    loading: 'Loading\u2026',
    loadFailed: 'Failed to load',
    retry: 'Retry',
    noMatches: 'No matching records',
    noRecords: 'No records',
    selectedCount: '{count} selected',
    tabs: 'Tabs',
    closeNotification: 'Close notification',
    invalidFormat: 'Check the input format',
    fieldRequired: 'Fill in this field',
    rangeUnder: 'Must be at least {value}',
    rangeOver: 'Must be at most {value}',
  }
  let labels = {}
  let numberFormat = new Intl.NumberFormat('en', { maximumFractionDigits: 2 })
  let collator = new Intl.Collator('en', { numeric: true, sensitivity: 'base' })
  // The host configures labels and locale after the script loads, so every
  // mounted component has to redraw the strings it already rendered.
  const mounted = new Set()
  function L(key, values) {
    const template = Object.hasOwn(labels, key)
      ? labels[key]
      : defaultLabels[key]
    if (!values) return template
    return template.replace(/\{(\w+)\}/g, (match, name) =>
      Object.hasOwn(values, name) ? String(values[name]) : match
    )
  }
  const icons = {
    table:
      '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M3 14h18M9 9v11"/>',
    card: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M6 9h6M6 14h12"/>',
    edit: '<path d="m4 16-1 5 5-1L20 8l-4-4zM13.5 6.5l4 4"/>',
    power: '<path d="M12 2v9M7 5.5a8 8 0 1 0 10 0"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v.2"/>',
    grid: '<rect x="3" y="3" width="7" height="7" rx="1.4"/><rect x="14" y="3" width="7" height="7" rx="1.4"/><rect x="3" y="14" width="7" height="7" rx="1.4"/><rect x="14" y="14" width="7" height="7" rx="1.4"/>',
    layers: '<path d="m3 8 9-5 9 5-9 5-9-5Zm0 4 9 5 9-5M3 16l9 5 9-5"/>',
    guide:
      '<path d="M4 4h6c2 0 2.5 1.5 2.5 2 0-.5.5-2 2.5-2h5v15h-5c-1.5 0-2.3.5-2.5 1.3-.3-.8-1-1.3-2.5-1.3H4zM12.5 7v13"/>',
    tokens:
      '<path d="m13 3 7 3-6 14-7-3z"/><path d="M10 7 5 8l3 11 4-1M5.5 12H3v9h10"/>',
    button:
      '<rect x="2.5" y="6" width="19" height="12" rx="3"/><path d="M8 12h8"/>',
    input:
      '<path d="M8 6H5a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h3m8-12h3a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-3M10 4h4m-2 0v16m-2 0h4"/>',
    select:
      '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m13 10 2.5 2.5L18 10M6 10h4"/>',
    switch:
      '<rect x="2" y="6" width="20" height="12" rx="6"/><circle cx="15.5" cy="12" r="3"/>',
    badge: '<path d="M4 4h8l9 9-8 8-9-9z"/><circle cx="8.5" cy="8.5" r="1"/>',
    code: '<path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 16"/>',
    model:
      '<path d="m12 2 7 4 3 7-5 7-8 2-7-6 1-8 9-6Z"/><path d="m12 7 5 3v5l-5 3-5-3v-5z"/>',
    embedding: '<path d="m3 8 9-5 9 5-9 5zM3 12l9 5 9-5M3 16l9 5 9-5"/>',
    vision:
      '<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="8.3" cy="9" r="1.4"/><path d="m5 18 5-5 3 2 4-5 3 4"/>',
    key: '<circle cx="8" cy="9" r="4.5"/><path d="m11.4 12.3 7.1 7.2 2-2-1.8-1.8 1.5-1.6-2.4-2.3-1.5 1.5-2.7-2.7"/>',
    quota: '<path d="M4 19V5m0 14h16M8 16v-4m5 4V8m5 8V5"/>',
    channel:
      '<circle cx="5" cy="12" r="2.5"/><circle cx="18" cy="5" r="2.5"/><circle cx="18" cy="19" r="2.5"/><path d="m7.2 10.8 8.6-4.6M7.2 13.2l8.6 4.6"/>',
    eye: '<path d="M2 12s3.6-6 10-6 10 6 10 6-3.6 6-10 6S2 12 2 12Z"/><circle cx="12" cy="12" r="2.7"/>',
    hidden:
      '<path d="m3 3 18 18M10.4 6.1c.5-.1 1-.1 1.6-.1 6.4 0 10 6 10 6-.7 1.1-1.5 2.1-2.5 3M6.4 7.5C3.7 9.2 2 12 2 12s3.6 6 10 6c1.7 0 3.1-.4 4.4-1"/>',
    copy: '<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>',
    check: '<path d="m4.5 12 5 5 10-11"/>',
    search:
      '<circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.3 15.3 5.2 5.2"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M4.9 4.9l1.5 1.5m11.2 11.2 1.5 1.5M4.9 19.1l1.5-1.5M17.6 6.4l1.5-1.5"/>',
    moon: '<path d="M20 15A8.8 8.8 0 0 1 9 4a8.9 8.9 0 1 0 11 11Z"/>',
    menu: '<path d="M3 6h18M3 12h18M3 18h18"/>',
    close: '<path d="m6 6 12 12M18 6 6 18"/>',
    download: '<path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5"/>',
    box: '<path d="m3 7 9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5m-9 5v10M7 4.7l10 5.4"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    terminal:
      '<rect x="2.5" y="4" width="19" height="16" rx="3"/><path d="m6.5 9 3 3-3 3m6 0h4"/>',
    hash: '<path d="M9 3 6 21m12-18-3 18M3.5 9h17m-18 6h17"/>',
  }
  function icon(name) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    for (const [key, value] of Object.entries({
      viewBox: '0 0 24 24',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.65',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      class: 'rg-icon',
      'aria-hidden': 'true',
      focusable: 'false',
    }))
      svg.setAttribute(key, value)
    svg.innerHTML = icons[name] || icons.box
    return svg
  }
  function element(tag, className, value) {
    const node = document.createElement(tag)
    if (className) node.className = className
    if (value != null) node.textContent = String(value)
    return node
  }
  function iconButton(label, name) {
    const node = element('button', 'rg-button')
    node.type = 'button'
    node.dataset.variant = 'quiet'
    node.dataset.size = 'sm'
    node.dataset.icon = ''
    node.title = label
    node.setAttribute('aria-label', label)
    node.append(icon(name))
    return node
  }
  async function copyText(value) {
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(value)
        return true
      } catch {
        /* Use the selection fallback. */
      }
    }
    const previous = document.activeElement
    const helper = element('textarea', 'rg-sr')
    helper.value = value
    helper.readOnly = true
    const host = previous?.closest('dialog[open]') || document.body
    host.append(helper)
    helper.select()
    let copied = false
    try {
      copied = document.execCommand('copy')
    } catch {
      /* Result is announced by the caller. */
    }
    helper.remove()
    if (previous instanceof HTMLElement) previous.focus({ preventScroll: true })
    return copied
  }
  function copyControl(getValue, label) {
    const button = iconButton(label, 'copy')
    const message = element('span', 'rg-sr')
    message.setAttribute('role', 'status')
    let reset
    button.addEventListener('click', async () => {
      const ok = await copyText(getValue())
      const result = ok ? L('copied') : L('copyFailedHint')
      if (!button.isConnected) return
      button.dataset.result = ok ? 'success' : 'error'
      button.replaceChildren(feedbackIcon(ok ? 'check' : 'close'))
      button.title = result
      button.setAttribute('aria-label', result)
      message.textContent = result
      clearTimeout(reset)
      reset = setTimeout(() => {
        delete button.dataset.result
        button.replaceChildren(icon('copy'))
        button.title = label
        button.setAttribute('aria-label', label)
        message.textContent = ''
      }, 1900)
    })
    return [button, message]
  }
  function feedbackIcon(name) {
    const next = icon(name)
    next.classList.add('rg-feedback-icon')
    return next
  }
  class ReactiveElement extends HTMLElement {
    connectedCallback() {
      mounted.add(this)
      this.render()
    }
    disconnectedCallback() {
      mounted.delete(this)
    }
    attributeChangedCallback(name, before, after) {
      if (before !== after && this.isConnected) this.render()
    }
    redraw() {
      if (this.isConnected) this.render()
    }
  }
  class ModelTag extends ReactiveElement {
    static observedAttributes = ['model', 'kind', 'provider']
    render() {
      const kind = this.getAttribute('kind') || 'chat'
      const labels = {
        chat: L('chat'),
        embedding: L('embedding'),
        vision: L('vision'),
      }
      if (!this.mark) {
        const root = element('span', 'rg-model')
        this.mark = element('span', 'rg-model-mark')
        const meta = element('span', 'rg-model-meta')
        this.nameText = element('strong')
        this.detail = element('small')
        meta.append(this.nameText, this.detail)
        root.append(this.mark, meta)
        this.replaceChildren(root)
      }
      if (kind !== this.mark.dataset.kind) {
        const glyph = kind === 'embedding' || kind === 'vision' ? kind : 'model'
        this.mark.replaceChildren(
          this.mark.firstChild ? feedbackIcon(glyph) : icon(glyph)
        )
        this.mark.dataset.kind = kind
      }
      const id = this.getAttribute('model')
      const typeLabel = Object.hasOwn(labels, kind) ? labels[kind] : L('model')
      this.nameText.textContent = id || L('noModel')
      this.detail.hidden = !id
      this.detail.textContent = id
        ? [this.getAttribute('provider'), typeLabel].filter(Boolean).join(' · ')
        : ''
    }
  }
  class ApiKey extends ReactiveElement {
    static observedAttributes = ['value', 'suffix']
    render() {
      const value = this.getAttribute('value') || ''
      const last = value
        ? value.slice(-4)
        : (this.getAttribute('suffix') || '').slice(-4)
      let revealed = false
      const masked = last ? '•••• •••• ' + last : L('noKey')
      const root = element('span', 'rg-key')
      const code = element('code', '', masked)
      root.append(code)
      if (value) {
        const toggle = iconButton(L('showKey'), 'eye')
        toggle.setAttribute('aria-pressed', 'false')
        toggle.addEventListener('click', () => {
          revealed = !revealed
          code.textContent = revealed ? value : masked
          toggle.setAttribute('aria-pressed', String(revealed))
          toggle.title = revealed ? L('hideKey') : L('showKey')
          toggle.setAttribute('aria-label', toggle.title)
          toggle.replaceChildren(feedbackIcon(revealed ? 'hidden' : 'eye'))
        })
        root.append(toggle, ...copyControl(() => value, L('copyKey')))
      }
      this.replaceChildren(root)
    }
  }
  function nonNegativeNumber(raw) {
    const n = Number(raw)
    return Number.isFinite(n) && n >= 0 ? n : 0
  }
  class QuotaMeter extends ReactiveElement {
    static observedAttributes = ['used', 'limit', 'label', 'unit']
    render() {
      const used = nonNegativeNumber(this.getAttribute('used'))
      const limit = nonNegativeNumber(this.getAttribute('limit'))
      const label = this.getAttribute('label') || L('quotaLabel')
      const unit = this.getAttribute('unit') ?? L('quotaUnit')
      const ratio = limit > 0 ? Math.round((used / limit) * 100) : null
      if (!this.track) {
        this.meter = element('div', 'rg-quota')
        const head = element('div', 'rg-quota-head')
        this.caption = element('strong')
        this.percentage = element('span')
        head.append(this.caption, this.percentage)
        this.track = element('span', 'rg-quota-track')
        this.progress = element('progress', 'rg-sr')
        this.fill = element('span', 'rg-quota-fill')
        this.fill.setAttribute('aria-hidden', 'true')
        this.track.append(this.progress, this.fill)
        this.total = element('small')
        this.meter.append(head, this.track, this.total)
        this.replaceChildren(this.meter)
      }
      this.meter.toggleAttribute('data-over', limit > 0 && used >= limit)
      this.caption.textContent = label
      this.percentage.textContent = ratio === null ? L('noLimit') : ratio + '%'
      this.track.hidden = ratio === null
      if (ratio !== null) {
        this.progress.max = limit
        this.progress.value = Math.min(used, limit)
        this.progress.setAttribute('aria-label', label)
        this.progress.setAttribute('aria-valuetext', ratio + '%')
        this.fill.style.transform = 'scaleX(' + Math.min(1, used / limit) + ')'
      }
      this.total.textContent =
        numberFormat.format(used) +
        (limit ? ' / ' + numberFormat.format(limit) : '') +
        ' ' +
        unit
    }
  }
  class ChannelStatus extends ReactiveElement {
    static observedAttributes = ['name', 'status', 'latency']
    render() {
      const states = {
        healthy: [L('healthy'), 'success'],
        degraded: [L('degraded'), 'warning'],
        offline: [L('offline'), 'danger'],
        unknown: [L('unknown'), 'neutral'],
      }
      const status = this.getAttribute('status') || 'unknown'
      const [label, tone] = Object.hasOwn(states, status)
        ? states[status]
        : states.unknown
      if (!this.badge) {
        const root = element('div', 'rg-channel')
        const mark = element('span', 'rg-channel-mark')
        mark.append(icon('channel'))
        const meta = element('span', 'rg-channel-meta')
        this.nameText = element('strong')
        this.timing = element('small')
        meta.append(this.nameText, this.timing)
        this.badge = element('span', 'rg-badge')
        this.badge.dataset.dot = ''
        root.append(mark, meta, this.badge)
        this.replaceChildren(root)
      }
      this.nameText.textContent =
        this.getAttribute('name') || L('unnamedChannel')
      const latency = this.getAttribute('latency')
      const timed =
        latency?.trim() &&
        Number.isFinite(Number(latency)) &&
        Number(latency) >= 0 &&
        ['healthy', 'degraded'].includes(status)
      this.timing.hidden = !timed
      this.timing.textContent = timed
        ? numberFormat.format(Number(latency)) + ' ms'
        : ''
      this.badge.dataset.tone = tone
      this.badge.textContent = label
    }
  }
  class CodeBlock extends ReactiveElement {
    static observedAttributes = ['language']
    set value(text) {
      this.source = String(text ?? '')
      if (this.isConnected) this.render()
    }
    get value() {
      return this.source ?? this.textContent
    }
    render() {
      if (this.source === undefined) this.source = this.textContent
      const root = element('div', 'rg-code')
      const head = element('div', 'rg-code-head')
      head.append(
        element('span', '', this.getAttribute('language') || L('codeLanguage')),
        ...copyControl(() => this.value, L('copyCode'))
      )
      const pre = element('pre')
      pre.tabIndex = 0
      pre.append(element('code', '', this.source))
      root.append(head, pre)
      this.replaceChildren(root)
    }
  }
  let sequence = 0
  const nextId = () => 'rg-ui-' + ++sequence
  const int = (raw, fallback, minimum = 1) => {
    const value = Number(raw)
    return raw != null &&
      raw !== '' &&
      Number.isSafeInteger(value) &&
      value >= minimum
      ? value
      : fallback
  }
  function action(label, variant = 'secondary') {
    const button = element('button', 'rg-button', label)
    button.type = 'button'
    button.dataset.variant = variant
    button.dataset.size = 'sm'
    return button
  }
  function signal(target, name, detail, cancelable = false) {
    return target.dispatchEvent(
      new CustomEvent(name, {
        detail,
        bubbles: true,
        composed: true,
        cancelable,
      })
    )
  }

  class Pagination extends ReactiveElement {
    static observedAttributes = ['total', 'page', 'page-size', 'sizes', 'label']
    render() {
      if (!this.nav) {
        this.nav = element('nav', 'rg-pager')
        this.range = element('span', 'rg-pager-range')
        this.range.setAttribute('aria-live', 'polite')
        this.sizeLabel = element('label', 'rg-pager-size', L('perPage'))
        const wrap = element('span', 'rg-select-wrap')
        this.sizeSelect = element('select', 'rg-select')
        wrap.append(this.sizeSelect)
        this.sizeLabel.append(wrap)
        this.prev = action(L('previousPage'))
        this.next = action(L('nextPage'))
        this.position = element('span', 'rg-pager-position')
        const controls = element('div', 'rg-pager-controls')
        controls.append(this.sizeLabel, this.prev, this.position, this.next)
        this.nav.append(this.range, controls)
        this.replaceChildren(this.nav)
        this.prev.addEventListener('click', () =>
          this.change(this.page - 1, this.size)
        )
        this.next.addEventListener('click', () =>
          this.change(this.page + 1, this.size)
        )
        this.sizeSelect.addEventListener('change', () =>
          this.change(1, Number(this.sizeSelect.value))
        )
      }
      // The pager chrome is built once, so the host-provided labels have to be
      // re-read on every render; the interface language can change at runtime.
      this.sizeLabel.firstChild.textContent = L('perPage')
      this.prev.textContent = L('previousPage')
      this.next.textContent = L('nextPage')
      const total = int(this.getAttribute('total'), 0, 0)
      this.size = int(this.getAttribute('page-size'), 10)
      const pages = Math.max(1, Math.ceil(total / this.size))
      this.page = Math.min(pages, int(this.getAttribute('page'), 1))
      this.nav.setAttribute(
        'aria-label',
        this.getAttribute('label') || L('pagination')
      )
      this.range.textContent = total
        ? L('pageRange', {
            from: (this.page - 1) * this.size + 1,
            to: Math.min(this.page * this.size, total),
            total,
          })
        : L('pageEmpty')
      this.position.textContent =
        (total ? this.page : 0) + ' / ' + (total ? pages : 0)
      this.prev.disabled = this.page <= 1
      this.next.disabled = this.page >= pages
      const sizes = [
        ...new Set(
          (this.getAttribute('sizes') || '')
            .split(',')
            .map((s) => int(s.trim(), 0))
            .filter(Boolean)
            .concat(this.size)
        ),
      ].sort((a, b) => a - b)
      this.sizeLabel.hidden = sizes.length < 2
      if (this.sizeSelect.dataset.options !== sizes.join(',')) {
        this.sizeSelect.replaceChildren(
          ...sizes.map((size) => new Option(String(size), String(size)))
        )
        this.sizeSelect.dataset.options = sizes.join(',')
      }
      this.sizeSelect.value = String(this.size)
    }
    change(page, size) {
      this.setAttribute('page-size', String(size))
      this.setAttribute('page', String(page))
      signal(this, 'rg-page-change', { page: this.page, pageSize: this.size })
    }
  }

  class DataTable extends HTMLElement {
    static observedAttributes = [
      'state',
      'page-size',
      'sizes',
      'label',
      'searchable',
      'selectable',
    ]
    constructor() {
      super()
      this.selected = new Set()
      this.page = 1
      this.query = ''
      this.rows = []
    }
    connectedCallback() {
      mounted.add(this)
      queueMicrotask(() => {
        if (this.isConnected) this.refresh()
      })
    }
    disconnectedCallback() {
      mounted.delete(this)
    }
    attributeChangedCallback(name, before, after) {
      if (!this.table || before === after) return
      if (name === 'page-size') this.page = 1
      if (name === 'selectable') this.refresh()
      else this.paint()
    }
    redraw() {
      if (this.table) {
        this.applyLabels()
        this.paint()
      }
    }
    // The strings that the table builds once — the search box, the sort
    // buttons and the selection checkboxes — have to be re-read whenever the
    // host changes the interface language.
    applyLabels() {
      this.search.placeholder = L('searchRecords')
      this.search.setAttribute('aria-label', L('searchRecords'))
      for (const th of this.table.tHead.rows[0].querySelectorAll(
        'th[data-sort]'
      )) {
        const button = th.querySelector('button[data-rg-sort]')
        if (button)
          button.setAttribute(
            'aria-label',
            L('sortBy', { column: button.textContent.trim() })
          )
      }
      if (this.all) this.all.setAttribute('aria-label', L('selectAllRows'))
      for (const [row, box] of this.boxes || []) {
        box.setAttribute(
          'aria-label',
          L('selectRowNamed', { name: row.dataset.label || row.dataset.id })
        )
      }
    }
    get selectedIds() {
      return [...this.selected]
    }
    clearSelection() {
      this.selected.clear()
      this.paint()
      this.announceSelection()
    }
    setFilter(predicate) {
      this.filterRow = typeof predicate === 'function' ? predicate : null
      this.page = 1
      this.paint()
    }
    announceSelection() {
      signal(this, 'rg-selection-change', { ids: this.selectedIds })
    }
    setup(table) {
      this.table = table
      this.table.classList.add('rg-data-table')
      this.toolbar = element('div', 'rg-table-toolbar')
      this.search = element('input', 'rg-input')
      this.search.type = 'search'
      this.search.placeholder = L('searchRecords')
      this.search.setAttribute('aria-label', L('searchRecords'))
      this.search.addEventListener('input', () => {
        this.query = this.search.value.trim().toLocaleLowerCase()
        this.page = 1
        this.paint()
      })
      const tools = this.querySelector(':scope > [data-rg-tools]')
      this.toolbar.append(this.search)
      if (tools) this.toolbar.append(tools)
      this.countSelected = element('span', 'rg-selected-count')
      this.toolbar.append(this.countSelected)
      this.scroll = element('div', 'rg-table-scroll')
      this.scroll.tabIndex = 0
      this.scroll.setAttribute('role', 'region')
      table.before(this.toolbar, this.scroll)
      this.scroll.append(table)
      this.pager = document.createElement('rg-pagination')
      this.scroll.after(this.pager)
      this.pager.addEventListener('rg-page-change', (e) => {
        if (e.detail.pageSize !== int(this.getAttribute('page-size'), 10))
          this.setAttribute('page-size', String(e.detail.pageSize))
        this.page = e.detail.page
        this.paint()
      })
      this.table.addEventListener('click', (e) => {
        const sort = e.target.closest('button[data-rg-sort]')
        if (sort && sort.closest('table') === table) {
          const th = sort.closest('th')
          this.desc = this.sortHeading === th && !this.desc
          this.sortHeading = th
          this.page = 1
          this.paint()
        }
      })
      this.table.addEventListener('change', (e) => {
        const box = e.target
        if (
          !(box instanceof HTMLInputElement) ||
          !box.matches('input[data-rg-check]') ||
          box.closest('table') !== table
        )
          return
        const rows = box === this.all ? this.visible : [box.closest('tr')]
        for (const row of rows) {
          const id = row.dataset.id
          if (box.checked) this.selected.add(id)
          else this.selected.delete(id)
        }
        this.updateChecks()
        this.announceSelection()
      })
    }
    checkBox(label) {
      const box = element('input', 'rg-check')
      box.type = 'checkbox'
      box.dataset.rgCheck = ''
      box.setAttribute('aria-label', label)
      return box
    }
    refresh() {
      if (!this.table) {
        const table = this.querySelector(':scope > table')
        if (!table?.tHead?.rows.length || !table.tBodies.length) return
        this.setup(table)
      }
      const head = this.table.tHead.rows[0]
      this.body = this.table.tBodies[0]
      this.messageRow?.remove()
      this.rows = [...this.body.rows]
      for (const th of head.querySelectorAll('th[data-sort]')) {
        if (th.querySelector('button[data-rg-sort]')) continue
        const title = th.textContent.trim()
        const button = element('button', 'rg-sort-button', title)
        button.type = 'button'
        button.dataset.rgSort = ''
        button.setAttribute('aria-label', L('sortBy', { column: title }))
        const mark = element('span', 'rg-sort-mark')
        mark.setAttribute('aria-hidden', 'true')
        button.append(mark)
        th.replaceChildren(button)
      }
      const selectable = this.hasAttribute('selectable')
      if (selectable && !this.all) {
        const th = element('th', 'rg-select-cell')
        th.scope = 'col'
        this.all = this.checkBox(L('selectAllRows'))
        th.append(this.all)
        head.prepend(th)
      } else if (!selectable && this.all) {
        this.all.parentElement.remove()
        this.all = null
        this.selected.clear()
      }
      const keys = new Set()
      this.boxes = new Map()
      for (const row of this.rows) {
        if (!row.dataset.id) row.dataset.id = nextId()
        keys.add(row.dataset.id)
        let cell = row.querySelector(':scope > .rg-select-cell')
        if (selectable) {
          if (!cell) {
            cell = element('td', 'rg-select-cell')
            cell.append(this.checkBox(L('selectRow')))
            row.prepend(cell)
          }
          const box = cell.firstElementChild
          box.setAttribute(
            'aria-label',
            L('selectRowNamed', { name: row.dataset.label || row.dataset.id })
          )
          this.boxes.set(row, box)
        } else if (cell) cell.remove()
      }
      for (const id of this.selected)
        if (!keys.has(id)) this.selected.delete(id)
      this.messageRow = element('tr')
      this.messageCell = element('td', 'rg-table-message')
      this.messageRow.append(this.messageCell)
      this.body.append(this.messageRow)
      this.applyLabels()
      this.paint()
    }
    paint() {
      if (!this.messageCell) return
      const label =
        this.getAttribute('label') ||
        this.table.caption?.textContent ||
        L('dataTable')
      this.scroll.setAttribute('aria-label', L('tableScrollable', { label }))
      this.search.hidden = !this.hasAttribute('searchable')
      const query = this.search.hidden ? '' : this.query
      const rows = this.rows.filter(
        (row) =>
          (!this.filterRow || this.filterRow(row)) &&
          (!query ||
            [...row.cells].some(
              (cell) =>
                !cell.hasAttribute('data-no-search') &&
                cell.textContent.toLocaleLowerCase().includes(query)
            ))
      )
      const head = this.table.tHead.rows[0]
      for (const th of head.cells) {
        if (th === this.sortHeading)
          th.setAttribute('aria-sort', this.desc ? 'descending' : 'ascending')
        else th.removeAttribute('aria-sort')
      }
      if (this.sortHeading?.parentElement === head) {
        const col = this.sortHeading.cellIndex
        const numeric = this.sortHeading.dataset.sort === 'number'
        const value = (row) =>
          row.cells[col]?.dataset.value ??
          row.cells[col]?.textContent.trim() ??
          ''
        rows.sort((a, b) => {
          const left = value(a),
            right = value(b)
          const cmp = numeric
            ? (Number(left) || 0) - (Number(right) || 0)
            : collator.compare(left, right)
          return this.desc ? -cmp : cmp
        })
      }
      const size = int(this.getAttribute('page-size'), 10)
      const state = this.getAttribute('state') || 'ready'
      const total = state === 'ready' ? rows.length : 0
      this.page = Math.min(
        Math.max(this.page, 1),
        Math.max(1, Math.ceil(total / size))
      )
      this.visible = total
        ? rows.slice((this.page - 1) * size, this.page * size)
        : []
      const shown = new Set(this.visible)
      for (const row of this.rows) row.hidden = !shown.has(row)
      // Reorder only when sorting changes the visible sequence. Ordinary selection keeps cell focus.
      const visibleInDom = [...this.body.rows].filter((row) => shown.has(row))
      if (this.visible.some((row, i) => row !== visibleInDom[i]))
        for (const row of this.visible)
          this.body.insertBefore(row, this.messageRow)
      this.messageRow.hidden = this.visible.length > 0
      this.messageCell.colSpan = head.cells.length
      this.table.setAttribute('aria-busy', String(state === 'loading'))
      if (!this.messageRow.hidden) {
        const message =
          state === 'loading'
            ? L('loading')
            : state === 'error'
              ? L('loadFailed')
              : this.rows.length
                ? L('noMatches')
                : L('noRecords')
        this.messageCell.textContent = message
        if (state === 'error') {
          const retry = action(L('retry'), 'quiet')
          retry.addEventListener('click', () => signal(this, 'rg-retry', {}))
          this.messageCell.append(' ', retry)
        }
      }
      const attrs = {
        total,
        page: this.page,
        'page-size': size,
        sizes: this.getAttribute('sizes') || '',
        label: L('paginationFor', { label }),
      }
      for (const [key, value] of Object.entries(attrs))
        if (this.pager.getAttribute(key) !== String(value))
          this.pager.setAttribute(key, String(value))
      this.updateChecks()
    }
    updateChecks() {
      for (const [row, box] of this.boxes || []) {
        box.checked = this.selected.has(row.dataset.id)
        row.toggleAttribute('data-selected', box.checked)
      }
      if (this.all) {
        const count = this.visible.filter((row) =>
          this.selected.has(row.dataset.id)
        ).length
        this.all.disabled = !this.visible.length
        this.all.checked = !!count && count === this.visible.length
        this.all.indeterminate = count > 0 && count < this.visible.length
      }
      this.countSelected.hidden = !this.selected.size
      this.countSelected.textContent = this.selected.size
        ? L('selectedCount', { count: this.selected.size })
        : ''
      this.toolbar.hidden =
        this.search.hidden &&
        !this.toolbar.querySelector('[data-rg-tools]') &&
        !this.selected.size
    }
  }
  class Tabs extends HTMLElement {
    static observedAttributes = ['value', 'label']
    connectedCallback() {
      mounted.add(this)
      queueMicrotask(() => {
        if (!this.isConnected) return
        if (!this.list) {
          this.list = element('div', 'rg-tab-list')
          this.list.setAttribute('role', 'tablist')
          this.prepend(this.list)
          this.list.addEventListener('click', (e) => {
            const b = e.target.closest('[role=tab]')
            if (b) this.select(b)
          })
          this.list.addEventListener('keydown', (e) => {
            const buttons = [
              ...this.list.querySelectorAll('button:not(:disabled)'),
            ]
            if (!buttons.includes(e.target)) return
            const i = buttons.indexOf(e.target),
              last = buttons.length - 1
            const positions = {
              Home: 0,
              End: last,
              ArrowLeft: (i + last) % buttons.length,
              ArrowRight: (i + 1) % buttons.length,
            }
            if (Object.hasOwn(positions, e.key)) {
              e.preventDefault()
              const b = buttons[positions[e.key]]
              b.focus()
              this.select(b)
            }
          })
          this.observer = new MutationObserver((records) => {
            if (
              records.some(
                (r) =>
                  (r.type === 'childList' && r.target === this) ||
                  (r.type === 'attributes' &&
                    r.target.parentElement === this &&
                    r.target !== this.list)
              )
            )
              this.refresh()
          })
        }
        this.refresh()
        this.observer.observe(this, {
          childList: true,
          attributes: true,
          subtree: true,
          attributeFilter: ['data-tab', 'data-label', 'data-disabled'],
        })
      })
    }
    disconnectedCallback() {
      mounted.delete(this)
      this.observer?.disconnect()
    }
    attributeChangedCallback() {
      if (this.panels) this.sync()
    }
    redraw() {
      if (this.panels) this.sync()
    }
    refresh() {
      const focusKey = this.list.contains(document.activeElement)
        ? document.activeElement.dataset.key
        : null
      this.panels = [...this.children].filter((el) =>
        el.hasAttribute('data-tab')
      )
      this.list.replaceChildren(
        ...this.panels.map((panel) => {
          if (!panel.id) panel.id = nextId()
          const b = element(
            'button',
            'rg-tab',
            panel.dataset.label || panel.dataset.tab
          )
          b.type = 'button'
          b.dataset.key = panel.dataset.tab
          b.id = nextId()
          b.setAttribute('role', 'tab')
          b.setAttribute('aria-controls', panel.id)
          b.disabled = panel.hasAttribute('data-disabled')
          panel.setAttribute('role', 'tabpanel')
          panel.setAttribute('aria-labelledby', b.id)
          panel.tabIndex = 0
          return b
        })
      )
      this.sync()
      if (focusKey)
        (
          [...this.list.children].find(
            (b) => b.dataset.key === focusKey && !b.disabled
          ) || this.list.querySelector('[aria-selected="true"]')
        )?.focus()
    }
    sync() {
      this.list.setAttribute(
        'aria-label',
        this.getAttribute('label') || L('tabs')
      )
      const buttons = [...this.list.children]
      const active =
        buttons.find(
          (b) => !b.disabled && b.dataset.key === this.getAttribute('value')
        ) || buttons.find((b) => !b.disabled)
      buttons.forEach((b, i) => {
        const on = b === active
        b.tabIndex = on ? 0 : -1
        b.setAttribute('aria-selected', String(on))
        this.panels[i].hidden = !on
      })
    }
    select(b) {
      if (b.disabled || b.getAttribute('aria-selected') === 'true') return
      this.setAttribute('value', b.dataset.key)
      signal(this, 'rg-tab-change', { value: b.dataset.key })
    }
  }

  class Popover extends HTMLElement {
    connectedCallback() {
      queueMicrotask(() => {
        if (this.isConnected) this.setup()
      })
    }
    setup() {
      const button = this.querySelector(':scope > button'),
        panel = this.querySelector(':scope > [popover]')
      if (!button || !panel) return
      this.cleanup?.abort()
      this.cleanup = new AbortController()
      const options = { signal: this.cleanup.signal }
      this.panel = panel
      if (!panel.id) panel.id = nextId()
      panel.classList.add('rg-popover-panel')
      panel.setAttribute('popover', 'auto')
      button.type = 'button'
      button.setAttribute('popovertarget', panel.id)
      button.setAttribute('aria-controls', panel.id)
      button.setAttribute('aria-expanded', 'false')
      const position = () => {
        if (!panel.matches(':popover-open')) return
        const anchor = button.getBoundingClientRect(),
          rect = panel.getBoundingClientRect()
        const width = document.documentElement.clientWidth,
          height = document.documentElement.clientHeight,
          gap = 8
        const above =
          height - anchor.bottom - gap < rect.height &&
          anchor.top > height - anchor.bottom
        panel.style.left =
          Math.max(gap, Math.min(anchor.left, width - rect.width - gap)) + 'px'
        panel.style.top =
          Math.max(
            gap,
            Math.min(
              height - rect.height - gap,
              above ? anchor.top - rect.height - gap : anchor.bottom + gap
            )
          ) + 'px'
      }
      panel.addEventListener(
        'beforetoggle',
        (e) => {
          if (e.newState === 'open') {
            panel.style.visibility = 'hidden'
            requestAnimationFrame(() => {
              position()
              panel.style.visibility = ''
            })
          }
        },
        options
      )
      panel.addEventListener(
        'toggle',
        () => {
          const open = panel.matches(':popover-open')
          button.setAttribute('aria-expanded', String(open))
          this.tracking?.abort()
          if (open) {
            position()
            this.tracking = new AbortController()
            window.addEventListener('resize', position, {
              signal: this.tracking.signal,
            })
            window.addEventListener('scroll', position, {
              capture: true,
              passive: true,
              signal: this.tracking.signal,
            })
          }
        },
        options
      )
    }
    disconnectedCallback() {
      this.tracking?.abort()
      this.cleanup?.abort()
    }
  }

  class Toasts extends HTMLElement {
    constructor() {
      super()
      this.pending = new Set()
    }
    show(message, { tone = 'info', timeout = 4500 } = {}) {
      const row = element('div', 'rg-toast-item')
      row.dataset.tone = ['success', 'warning', 'danger', 'info'].includes(tone)
        ? tone
        : 'info'
      const text = element('span', 'rg-toast-text')
      text.setAttribute('role', tone === 'danger' ? 'alert' : 'status')
      const close = iconButton(L('closeNotification'), 'close')
      row.append(
        icon(
          tone === 'success' ? 'check' : tone === 'danger' ? 'close' : 'badge'
        ),
        text,
        close
      )
      this.append(row)
      text.textContent = String(message)
      let timer,
        started,
        remaining = Number.isFinite(Number(timeout))
          ? Math.max(0, Number(timeout))
          : 4500
      const hide = () => {
        clearTimeout(timer)
        this.pending.delete(hide)
        row.remove()
      }
      const pause = () => {
        if (timer != null) {
          clearTimeout(timer)
          timer = null
          remaining = Math.max(1, remaining - (performance.now() - started))
        }
      }
      const resume = () => {
        if (!remaining || timer != null || row.matches(':hover,:focus-within'))
          return
        started = performance.now()
        timer = setTimeout(hide, remaining)
      }
      row.addEventListener('mouseenter', pause)
      row.addEventListener('mouseleave', resume)
      row.addEventListener('focusin', pause)
      row.addEventListener('focusout', () => queueMicrotask(resume))
      close.addEventListener('click', hide)
      this.pending.add(hide)
      resume()
      return hide
    }
    disconnectedCallback() {
      for (const hide of this.pending) hide()
    }
  }
  function toast(message, options) {
    const parent =
      document.activeElement?.closest('dialog[open]') || document.body
    let host = parent.querySelector(':scope > rg-toasts[data-rg-global]')
    if (!host) {
      host = document.createElement('rg-toasts')
      host.dataset.rgGlobal = ''
      parent.append(host)
    }
    return host.show(message, options)
  }

  class ValidatedForm extends HTMLElement {
    connectedCallback() {
      queueMicrotask(() => {
        const form = this.querySelector('form')
        if (!this.isConnected || !form) return
        this.listeners?.abort()
        this.listeners = new AbortController()
        const options = { signal: this.listeners.signal }
        form.noValidate = true
        form.addEventListener(
          'submit',
          (e) => {
            e.preventDefault()
            const controls = [...form.elements].filter(
              (field) => field.willValidate
            )
            const invalid = controls.filter((field) => !this.checkField(field))
            if (invalid.length) {
              invalid[0].focus()
              return
            }
            if (this.hasAttribute('pending')) return
            const handled = !signal(
              this,
              'rg-submit',
              { form, data: new FormData(form) },
              true
            )
            if (!handled && this.hasAttribute('success-message'))
              toast(this.getAttribute('success-message'), { tone: 'success' })
          },
          options
        )
        const recheck = (e) => {
          if (e.target.getAttribute('aria-invalid') === 'true')
            this.checkField(e.target)
        }
        form.addEventListener('input', recheck, options)
        form.addEventListener('change', recheck, options)
        form.addEventListener(
          'reset',
          () =>
            queueMicrotask(() => {
              for (const field of form.elements)
                if (field.dataset.rgErrorId) this.clearError(field)
            }),
          options
        )
      })
    }
    disconnectedCallback() {
      this.listeners?.abort()
    }
    clearError(field) {
      const id = field.dataset.rgErrorId
      if (!id) return
      this.querySelector('#' + id)?.remove()
      const ids = (field.getAttribute('aria-describedby') || '')
        .split(/\s+/)
        .filter((item) => item && item !== id)
      if (ids.length) field.setAttribute('aria-describedby', ids.join(' '))
      else field.removeAttribute('aria-describedby')
      field.removeAttribute('aria-invalid')
      delete field.dataset.rgErrorId
    }
    checkField(field) {
      const blank =
        field.required &&
        ['text', 'search', 'textarea'].includes(field.type) &&
        !field.value.trim()
      if (!blank && field.validity.valid) {
        this.clearError(field)
        return true
      }
      const v = field.validity
      let message = field.validationMessage
      if (v.customError) message = field.validationMessage
      else if (v.badInput) message = L('invalidFormat')
      else if (blank || v.valueMissing)
        message = field.dataset.requiredMessage || L('fieldRequired')
      else if (v.rangeUnderflow) message = L('rangeUnder', { value: field.min })
      else if (v.rangeOverflow) message = L('rangeOver', { value: field.max })
      else if (v.typeMismatch || v.patternMismatch || v.stepMismatch)
        message = L('invalidFormat')
      if (!field.dataset.rgErrorId) {
        const error = element('small', 'rg-form-error')
        error.id = nextId()
        // A referenced description is announced even when excluded from a wrapping label's name.
        if (field.closest('label')) error.setAttribute('aria-hidden', 'true')
        const target = field.closest('.rg-select-wrap') || field
        target.after(error)
        field.dataset.rgErrorId = error.id
        field.setAttribute(
          'aria-describedby',
          [field.getAttribute('aria-describedby'), error.id]
            .filter(Boolean)
            .join(' ')
        )
      }
      field.setAttribute('aria-invalid', 'true')
      this.querySelector('#' + field.dataset.rgErrorId).textContent = message
      return false
    }
  }
  // Native dialogs retain focus trapping, Escape and method="dialog" semantics.
  document.addEventListener('click', (e) => {
    const b = e.target.closest('[data-rg-open],[data-rg-close],[data-rg-toast]')
    if (!b || b.disabled) return
    if (b.hasAttribute('data-rg-open')) {
      const dialog = document.getElementById(b.dataset.rgOpen)
      if (dialog instanceof HTMLDialogElement && !dialog.open) {
        dialog.returnValue = ''
        dialog.showModal()
      }
    } else if (b.hasAttribute('data-rg-close'))
      b.closest('dialog')?.close(b.dataset.rgClose)
    else toast(b.dataset.rgToast, { tone: b.dataset.tone || 'info' })
  })
  const components = {
    'rg-model': ModelTag,
    'rg-key': ApiKey,
    'rg-quota': QuotaMeter,
    'rg-channel': ChannelStatus,
    'rg-code': CodeBlock,
    'rg-pagination': Pagination,
    'rg-table': DataTable,
    'rg-tabs': Tabs,
    'rg-popover': Popover,
    'rg-toasts': Toasts,
    'rg-form': ValidatedForm,
  }
  for (const [name, component] of Object.entries(components))
    if (!customElements.get(name)) customElements.define(name, component)
  function configure(options = {}) {
    if (options.labels && typeof options.labels === 'object')
      labels = { ...options.labels }
    if (typeof options.locale === 'string' && options.locale) {
      try {
        numberFormat = new Intl.NumberFormat(options.locale, {
          maximumFractionDigits: 2,
        })
      } catch {
        /* Keep the current format. */
      }
      try {
        collator = new Intl.Collator(options.locale, {
          numeric: true,
          sensitivity: 'base',
        })
      } catch {
        /* Keep the current collator. */
      }
    }
    // The components render their chrome once, so a late configure() call —
    // the host injects the translated labels after this script loads — has to
    // ask every mounted component to draw again.
    for (const instance of mounted) instance.redraw?.()
  }
  window.RelayUI = Object.freeze({
    version: '0.3.0',
    icon,
    copyText,
    toast,
    configure,
    label: L,
  })
})()
