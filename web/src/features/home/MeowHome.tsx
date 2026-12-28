import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  KeyRound,
  Layers,
  Pause,
  Play,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'

import { FinishArt } from './FinishArt'
import { GatewayArt } from './GatewayArt'
import type { HomeTemplate } from './template'

import '@/styles/meowarch.css'

export function MeowHome({ config }: { config: HomeTemplate }) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const [paused, setPaused] = useState(false)
  const server =
    typeof status?.server_address === 'string'
      ? status.server_address.trim()
      : ''
  const base = `${(server || window.location.origin).replace(/\/+$/, '')}/v1`
  const docs =
    typeof status?.docs_link === 'string' &&
    /^https?:\/\//i.test(status.docs_link)
      ? status.docs_link
      : 'https://docs.newapi.pro/'
  const siteName = status?.system_name || 'MeowArch API'
  const actions = (
    <>
      <Link className='mh5-primary' to='/sign-up'>
        {t('Get Started')}
        <ArrowRight className='mh5-icon' />
      </Link>
      <Link className='mh5-link' to='/pricing'>
        {t('Pricing')}
      </Link>
      <Link className='mh5-link mh5-console' to='/dashboard'>
        {t('Dashboard')}
        <ArrowUpRight className='mh5-icon' />
      </Link>
    </>
  )
  return (
    <main id='meowarch-home-v5' data-mh-paused={paused}>
      <div className='mh5-wrap'>
        <section className='mh5-hero'>
          <div className='mh5-lead'>
            <div className='mh5-wordmark mh5-rise'>
              <span className='mh5-dot' />
              {siteName}
            </div>
            <h1 className='mh5-rise mh5-rise-2'>
              {config.title || t('Many models,')}
              <br />
              <span>{config.accent || t('one endpoint.')}</span>
            </h1>
            <div className='mh5-rise mh5-rise-3'>
              <p className='mh5-intro'>
                {config.intro ||
                  t(
                    'Choose models through a single API gateway and keep using your familiar tools.'
                  )}
              </p>
              <div className='mh5-actions'>{actions}</div>
              <div className='mh5-base'>
                <div className='mh5-label'>
                  {t('Base URL')} · {t('OpenAI Compatible')}
                </div>
                <div className='mh5-base-line'>
                  <code>{base}</code>
                  <CopyButton className='mh5-copy' value={base} />
                </div>
              </div>
            </div>
          </div>
          <figure className='mh5-art mh5-rise mh5-rise-2'>
            <GatewayArt />
            <figcaption>
              <span>Chat · Responses · Claude · Gemini</span>
              <Button
                variant='ghost'
                className='mh5-pause'
                aria-pressed={paused}
                onClick={() => setPaused(!paused)}
              >
                {paused ? <Play /> : <Pause />}
                {t('Pause animation')}
              </Button>
            </figcaption>
          </figure>
        </section>
        <section className='mh5-section mh5-resource'>
          <div className='mh5-section-copy'>
            <h2>{t('Resources')}</h2>
          </div>
          <div className='mh5-resource-board'>
            {config.clients.length > 0 && (
              <div className='mh5-resource-group'>
                {config.clients.map((item) => (
                  <a
                    key={item.href}
                    className='mh5-resource-link'
                    href={item.href}
                    target='_blank'
                    rel='noopener noreferrer'
                  >
                    <span className='mh5-resource-glyph'>
                      <Layers />
                    </span>
                    <span>{item.name}</span>
                    <ArrowUpRight className='mh5-icon' />
                  </a>
                ))}
              </div>
            )}
            <div className='mh5-resource-group'>
              <a
                className='mh5-resource-link'
                href={docs}
                target='_blank'
                rel='noopener noreferrer'
              >
                <span className='mh5-resource-glyph'>
                  <BookOpen />
                </span>
                <span>{t('footer.columns.docs.links.apiDocs')}</span>
                <ArrowUpRight className='mh5-icon' />
              </a>
              <Link className='mh5-resource-link' to='/keys'>
                <span className='mh5-resource-glyph'>
                  <KeyRound />
                </span>
                <span>{t('API Keys')}</span>
                <ArrowRight className='mh5-icon' />
              </Link>
            </div>
          </div>
        </section>
        {config.friends.length > 0 && (
          <section className='mh5-section mh5-friends'>
            <div className='mh5-section-copy'>
              <h2>{t('Friend links')}</h2>
            </div>
            <div className='mh5-list'>
              {config.friends.map((item) => {
                const host = new URL(item.href).hostname
                const qiezic = host === 'www.qiezic.com'
                return (
                  <a
                    key={item.href}
                    className='mh5-friend'
                    href={item.href}
                    target='_blank'
                    rel='noopener noreferrer'
                  >
                    <span className='mh5-friend-glyph' aria-hidden='true'>
                      {qiezic ? (
                        <img src='/qiezic.png' alt='' width={30} height={30} />
                      ) : (
                        item.name.slice(0, 1)
                      )}
                    </span>
                    <span className='mh5-friend-text'>
                      <strong>{item.name}</strong>
                      <span className='mh5-intro-friend'>
                        {item.description ||
                          (qiezic &&
                            t(
                              'Cloud servers, dedicated hosting, network protection and CDN services.'
                            ))}
                      </span>
                      <small>{host}</small>
                    </span>
                    <ArrowUpRight className='mh5-icon' />
                  </a>
                )
              })}
            </div>
          </section>
        )}
        <section className='mh5-finish'>
          <FinishArt />
          <div className='mh5-finish-copy'>
            <h2>{siteName}</h2>
          </div>
          <div className='mh5-finish-actions'>{actions}</div>
        </section>
      </div>
    </main>
  )
}
