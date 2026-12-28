export function FinishArt() {
  return (
    <svg
      className='mh5-finish-art'
      viewBox='0 0 152 110'
      xmlns='http://www.w3.org/2000/svg'
      aria-hidden='true'
    >
      <ellipse cx='83' cy='88' rx='66' ry='20' fill='url(#mh5-floor)' />
      <g className='mh5-plane-edge'>
        <path
          d='M18 71 76 99 135 71 V77 L76 105 18 77Z'
          fill='url(#mh5-base-left)'
        />
        <path d='M76 99 135 71 V77 L76 105Z' fill='url(#mh5-base-right)' />
        <path d='M18 71 76 43 135 71 76 99Z' fill='url(#mh5-base-top)' />
        <path
          d='M25 64 76 39 127 64 V68 L76 93 25 68Z'
          fill='url(#mh5-base-left)'
        />
        <path d='M25 64 76 39 127 64 76 89Z' fill='url(#mh5-glass-top)' />
        <g transform='matrix(.30 .12 0 .30 53 6)'>
          <path
            transform='translate(16 -14)'
            d='M0 174V87C0 39 38 0 85 0C132 0 170 39 170 87V174H139V87C139 57 115 32 85 32C55 32 31 57 31 87V174Z'
            fill='url(#mh5-arch-side)'
          />
          <path
            d='M85 0C132 0 170 39 170 87V174L186 160V73C186 25 148 -14 101 -14Z'
            fill='url(#mh5-arch-side)'
          />
          <path
            d='M31 174V87C31 57 55 32 85 32L101 18C71 18 47 43 47 73V160Z'
            fill='url(#mh5-arch-interior)'
          />
          <path
            d='M0 174V87C0 39 38 0 85 0C132 0 170 39 170 87V174H139V87C139 57 115 32 85 32C55 32 31 57 31 87V174Z'
            fill='url(#mh5-arch-front)'
          />
          <path
            d='M2 172V87C2 40 39 2 85 2C130 2 168 40 168 87V172'
            stroke='var(--mh5-rim)'
            strokeWidth='3'
            fill='none'
          />
        </g>
        <path
          d='M8 57 32 57 77 70 143 96'
          stroke='var(--mh5-signal)'
          strokeWidth='1.3'
          strokeLinecap='round'
          fill='none'
          opacity='.75'
        />
        <circle
          cx='8'
          cy='57'
          r='2.1'
          fill='var(--mh5-surface)'
          stroke='var(--mh5-signal)'
        />
        <circle
          cx='143'
          cy='96'
          r='2.1'
          fill='var(--mh5-surface)'
          stroke='var(--mh5-signal)'
        />
      </g>
    </svg>
  )
}
