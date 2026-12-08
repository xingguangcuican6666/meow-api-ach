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
import { Link } from '@tanstack/react-router'
import { BookOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { RelayUiTable } from '@/components/relay-ui/table'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import { CTA, HowItWorks } from './components'
import {
  getDefaultFeatures,
  getDefaultStats,
  getGatewayFeatures,
} from './constants'

/**
 * Landing page for the relay console. It keeps the classic page's copy and
 * data sources but rearranges them into the relay-ui page language: an
 * overview band, a billing table built with `rg-table`, and plain `rg-card`
 * articles. The classic landing page in `sections/` is untouched.
 */
export function RelayHome() {
  const { t, i18n } = useTranslation()
  const { status } = useStatus()
  const { auth } = useAuthStore()
  const isAuthenticated = !!auth.user
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const stats = getDefaultStats(t)
  const features = getDefaultFeatures(t)
  const gatewayFeatures = getGatewayFeatures(t)
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'
  const docsIsExternal = docsUrl.startsWith('http')

  // Billing rows come from the same constants the classic stats row prints.
  // `rg-table` owns search, sorting and paging; each row's displayed string is
  // paired with `data-value` so the numeric sort uses the underlying number.
  const billingRows = stats.map((stat, index) => ({
    id: `usage-${index}`,
    name: stat.description,
    value: Number(stat.value),
    valueText: `${formatNumber(Number(stat.value), locale)}${stat.suffix}`,
  }))

  return (
    <>
      <section className='rg-landing-hero'>
        <div className='rg-landing-hero-copy'>
          <h1 className='rg-landing-title'>
            {t('Unified API Gateway for')}{' '}
            <span>{t('Vast Range of AI Models')}</span>
          </h1>
          <p className='rg-landing-lead'>
            {t(
              'Access a vast selection of models via a standard, unified API protocol. Power AI applications, manage digital assets, and connect the Future.'
            )}
          </p>
          <div className='rg-landing-actions'>
            {isAuthenticated ? (
              <Button className='rg-button' render={<Link to='/dashboard' />}>
                {t('Go to Dashboard')}
              </Button>
            ) : (
              <>
                <Button className='rg-button' render={<Link to='/sign-up' />}>
                  {t('Get Started')}
                </Button>
                <Button
                  className='rg-button'
                  render={<Link to='/pricing' />}
                  data-variant='secondary'
                >
                  {t('View Pricing')}
                </Button>
              </>
            )}
            <Button
              className='rg-button'
              render={
                docsIsExternal ? (
                  <a href={docsUrl} target='_blank' rel='noopener noreferrer' />
                ) : (
                  <Link to={docsUrl} />
                )
              }
              data-variant='quiet'
            >
              <BookOpen className='size-4' />
              {t('Docs')}
            </Button>
          </div>
        </div>

        <article className='rg-card rg-landing-snapshot'>
          <div className='rg-landing-snapshot-head'>
            <h2>{t('Usage')}</h2>
            <span className='rg-badge' data-tone='success' data-dot>
              {t('Status')}
            </span>
          </div>
          <div className='rg-landing-stat-grid'>
            {stats.map((stat) => (
              <div key={stat.description} className='rg-landing-stat'>
                <span className='rg-card-value'>
                  {formatNumber(Number(stat.value), locale)}
                  {stat.suffix}
                </span>
                <small>{stat.description}</small>
              </div>
            ))}
          </div>
        </article>
      </section>

      <section className='rg-landing-section' aria-labelledby='relay-billing'>
        <div className='rg-landing-section-head'>
          <h2 id='relay-billing'>{t('Pricing')}</h2>
          <p>
            {t(
              'Supports one-click configuration and perfectly adapts to NewAPI multi-protocol configuration.'
            )}
          </p>
        </div>
        <RelayUiTable label={t('Pricing')} pageSize={10} searchable>
          <table aria-label={t('Pricing')}>
            <thead>
              <tr>
                <th scope='col' data-sort='text'>
                  {t('Type')}
                </th>
                <th scope='col' data-sort='number'>
                  {t('Usage')}
                </th>
              </tr>
            </thead>
            <tbody>
              {billingRows.map((row) => (
                <tr key={row.id} data-id={row.id}>
                  <td>{row.name}</td>
                  <td data-value={row.value}>{row.valueText}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </RelayUiTable>
      </section>

      <section className='rg-landing-section' aria-labelledby='relay-catalog'>
        <div className='rg-landing-section-head'>
          <h2 id='relay-catalog'>{t('Core Features')}</h2>
          <p>
            {t('Built for developers,')} {t('designed for scale')}
          </p>
        </div>
        <div className='rg-landing-card-grid'>
          {gatewayFeatures.slice(0, 8).map((feature) => (
            <article key={feature} className='rg-card'>
              <h3>{feature}</h3>
            </article>
          ))}
        </div>
      </section>

      <section className='rg-landing-section' aria-labelledby='relay-features'>
        <div className='rg-landing-section-head'>
          <h2 id='relay-features'>{t('Supported Applications')}</h2>
        </div>
        <div className='rg-landing-card-grid'>
          {features.map((feature) => (
            <article key={feature.title} className='rg-card'>
              <h3>{feature.title}</h3>
              <p>{feature.description}</p>
            </article>
          ))}{' '}
        </div>
      </section>

      <HowItWorks />
      <CTA isAuthenticated={isAuthenticated} />
    </>
  )
}
