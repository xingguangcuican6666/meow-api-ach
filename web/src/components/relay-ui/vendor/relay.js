/*
relay-ui 0.2.1 — Web Components and native controls for an AI gateway console.

Vendored verbatim from the "relay-ui-0.2.0" package supplied by the project
owner (package reports version 0.2.1). Files: tokens.css, relay.css,
relay-core.css, relay-overlay.css, relay.js, pages.js.

Modifications in this file are limited to making user-facing strings and
number formatting injectable through RelayUI.configure(), so the host project
i18n (and locale-aware number formatting) stays authoritative. Visual styles
and component behavior are unchanged.
*/
;(() => {
  'use strict'
  // Translated strings and the number locale are injected by the host through
  // RelayUI.configure(). These defaults only apply before the first configure().
  const defaultLabels = {
    chat: 'Chat model',
    embedding: 'Embedding model',
    vision: 'Vision model',
    model: 'Model',
    noModel: 'No model selected',
    noKey: 'API key not configured',
    showKey: 'Show API key',
    hideKey: 'Hide API key',
    copyKey: 'Copy API key',
    copied: 'Copied!',
    copyFailed: 'Failed to copy',
    quotaLabel: 'Token quota',
    noLimit: 'No limit set',
    healthy: 'Available',
    degraded: 'High latency',
    offline: 'Offline',
    unknown: 'Not tested',
    unnamedChannel: 'Unnamed channel',
    copyCode: 'Copy code',
    codeLanguage: 'CODE',
  }
  let labels = defaultLabels
  let numberLocale = 'en'
  let numberFormat = new Intl.NumberFormat(numberLocale, {
    maximumFractionDigits: 2,
  })
  function label(key) {
    return Object.hasOwn(labels, key) ? labels[key] : defaultLabels[key]
  }
  const icons = {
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
    chevron: '<path d="m7 9.5 5 5 5-5"/>',
    chevronLeft: '<path d="m14.5 6-6 6 6 6"/>',
    chevronRight: '<path d="m9.5 6 6 6-6 6"/>',
    more: '<circle cx="5" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.3" fill="currentColor" stroke="none"/>',
    trash:
      '<path d="M4 6.5h16M9.5 6.5V4.5h5v2M6 6.5l1 13.5h10l1-13.5M10 10.5v6m4-6v6"/>',
    edit: '<path d="M4 20h4l10.5-10.5a2.1 2.1 0 0 0-3-3L5 17zM13.5 7l3 3"/>',
    filter: '<path d="M3.5 5h17l-6.5 8v6l-4 2v-8z"/>',
    settings:
      '<circle cx="12" cy="12" r="2.8"/><path d="M12 3v2.2M12 18.8V21M3 12h2.2M18.8 12H21M5.6 5.6l1.6 1.6m9.6 9.6 1.6 1.6M5.6 18.4l1.6-1.6m9.6-9.6 1.6-1.6"/>',
    users:
      '<circle cx="9" cy="8.5" r="3.3"/><path d="M3 19.5c0-3 2.7-5 6-5s6 2 6 5M16 5.6a3.3 3.3 0 0 1 0 5.8M17.5 14.8c2.1.6 3.5 2.2 3.5 4.7"/>',
    activity: '<path d="M3 12h3.5L9 4.5 13 19l2.5-7H21"/>',
    docs: '<path d="M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6"/>',
    bell: '<path d="M6 16V10a6 6 0 0 1 12 0v6l1.5 2.5h-15zM10 21h4"/>',
    logout: '<path d="M14 4h-8v16h8M17 8.5 20.5 12 17 15.5M10 12h10"/>',
    calendar:
      '<rect x="3.5" y="5" width="17" height="15.5" rx="2.5"/><path d="M8 3v4m8-4v4M3.5 10h17"/>',
    clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
    shield:
      '<path d="M12 3 5 6v5.5c0 4.4 3 8 7 9.5 4-1.5 7-5.1 7-9.5V6z"/><path d="m9 12 2 2 4-4.5"/>',
    refresh:
      '<path d="M20 11A8 8 0 0 0 6.3 6.3L4 8.5M4 4v4.5h4.5M4 13a8 8 0 0 0 13.7 4.7L20 15.5M20 20v-4.5h-4.5"/>',
    route:
      '<circle cx="5" cy="6" r="2.2"/><circle cx="19" cy="18" r="2.2"/><path d="M7.2 6H13a3 3 0 0 1 0 6H9a3 3 0 0 0 0 6h7.8"/>',
    home: '<path d="m3.5 10.5 8.5-7 8.5 7V20h-6v-5.5h-5V20h-6z"/>',
    billing:
      '<rect x="2.5" y="5.5" width="19" height="13" rx="2.5"/><path d="M2.5 10h19M6 14.5h3"/>',
    webhook:
      '<path d="M9 8.5a3.5 3.5 0 1 1 2.6 5.9c-.9 1.6-1.8 2.6-3.1 4.6h5M15 15.5a3.5 3.5 0 1 0-1 4.5M18.5 8.5a3.5 3.5 0 0 0-6-1.5"/>',
    inbox:
      '<path d="M3 13.5 6 4h12l3 9.5V20H3z"/><path d="M3 13.5h5l1 2.5h6l1-2.5h5"/>',
    play: '<path d="M8 5.5v13l10-6.5z"/>',
    pause: '<path d="M8.5 5.5v13m7-13v13"/>',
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
      const result = ok ? label('copied') : label('copyFailed')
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
      this.render()
    }
    attributeChangedCallback(name, before, after) {
      if (before !== after && this.isConnected) this.render()
    }
  }
  class ModelTag extends ReactiveElement {
    static observedAttributes = ['model', 'kind', 'provider']
    render() {
      const kind = this.getAttribute('kind') || 'chat'
      const labelsByKind = {
        chat: label('chat'),
        embedding: label('embedding'),
        vision: label('vision'),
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
      const typeLabel = Object.hasOwn(labelsByKind, kind)
        ? labelsByKind[kind]
        : label('model')
      this.nameText.textContent = id || label('noModel')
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
      const masked = last ? '•••• •••• ' + last : label('noKey')
      const root = element('span', 'rg-key')
      const code = element('code', '', masked)
      root.append(code)
      if (value) {
        const toggle = iconButton(label('showKey'), 'eye')
        toggle.setAttribute('aria-pressed', 'false')
        toggle.addEventListener('click', () => {
          revealed = !revealed
          code.textContent = revealed ? value : masked
          toggle.setAttribute('aria-pressed', String(revealed))
          toggle.title = revealed ? label('hideKey') : label('showKey')
          toggle.setAttribute('aria-label', toggle.title)
          toggle.replaceChildren(feedbackIcon(revealed ? 'hidden' : 'eye'))
        })
        root.append(toggle, ...copyControl(() => value, label('copyKey')))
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
      const title = this.getAttribute('label') || label('quotaLabel')
      const unit = this.getAttribute('unit') ?? 'tokens'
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
      this.caption.textContent = title
      this.percentage.textContent =
        ratio === null ? label('noLimit') : ratio + '%'
      this.track.hidden = ratio === null
      if (ratio !== null) {
        this.progress.max = limit
        this.progress.value = Math.min(used, limit)
        this.progress.setAttribute('aria-label', title)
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
        healthy: [label('healthy'), 'success'],
        degraded: [label('degraded'), 'warning'],
        offline: [label('offline'), 'danger'],
        unknown: [label('unknown'), 'neutral'],
      }
      const status = this.getAttribute('status') || 'unknown'
      const [statusText, tone] = Object.hasOwn(states, status)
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
        this.getAttribute('name') || label('unnamedChannel')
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
      this.badge.textContent = statusText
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
        element(
          'span',
          '',
          this.getAttribute('language') || label('codeLanguage')
        ),
        ...copyControl(() => this.value, label('copyCode'))
      )
      const pre = element('pre')
      pre.tabIndex = 0
      pre.append(element('code', '', this.source))
      root.append(head, pre)
      this.replaceChildren(root)
    }
  }
  const components = {
    'rg-model': ModelTag,
    'rg-key': ApiKey,
    'rg-quota': QuotaMeter,
    'rg-channel': ChannelStatus,
    'rg-code': CodeBlock,
  }
  for (const [name, component] of Object.entries(components))
    if (!customElements.get(name)) customElements.define(name, component)
  function configure(options) {
    if (!options || typeof options !== 'object') return
    if (options.labels && typeof options.labels === 'object')
      labels = { ...defaultLabels, ...options.labels }
    if (typeof options.locale === 'string' && options.locale) {
      numberLocale = options.locale
      try {
        numberFormat = new Intl.NumberFormat(numberLocale, {
          maximumFractionDigits: 2,
        })
      } catch {
        numberFormat = new Intl.NumberFormat('en', { maximumFractionDigits: 2 })
      }
    }
    for (const selector of Object.keys(components)) {
      for (const el of document.querySelectorAll(selector)) el.render?.()
    }
  }

  window.RelayUI = Object.assign(window.RelayUI || {}, {
    version: '0.2.1',
    icon,
    copyText,
    icons,
    configure,
    label,
    get labels() {
      return { ...labels }
    },
  })
})()
