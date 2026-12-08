/*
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
  icons: Record<string, string>
  configure: (options: RelayUiConfigureOptions) => void
  label: (key: string) => string
  readonly labels: Record<string, string>
  pages?: {
    init: (root?: Document | Element) => void
    openDialog: (
      id: string | HTMLDialogElement,
      from?: Element
    ) => Element | null
    open: (trigger: Element) => void
    applyTheme: (theme: 'light' | 'dark', persist?: boolean) => void
  }
}

declare global {
  interface Window {
    RelayUI?: RelayUiRuntime
  }
}
