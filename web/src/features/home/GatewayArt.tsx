export function GatewayArt() {
  return (
    <svg
      viewBox='0 0 660 420'
      aria-hidden='true'
      xmlns='http://www.w3.org/2000/svg'
    >
      <defs>
        <radialGradient id='mh5-aura' cx='50%' cy='50%' r='50%'>
          <stop className='mh5-aura-stop' stopOpacity='.92' />
          <stop className='mh5-aura-stop' offset='1' stopOpacity='0' />
        </radialGradient>
        <radialGradient id='mh5-floor'>
          <stop className='mh5-shadow-stop' stopOpacity='.20' />
          <stop className='mh5-shadow-stop' offset='.54' stopOpacity='.075' />
          <stop className='mh5-shadow-stop' offset='1' stopOpacity='0' />
        </radialGradient>
        <linearGradient id='mh5-base-top' x1='0' y1='0' x2='.9' y2='1'>
          <stop className='mh5-stone0' />
          <stop className='mh5-stone1' offset='.46' />
          <stop className='mh5-stone2' offset='1' />
        </linearGradient>
        <linearGradient id='mh5-base-left' x1='0' y1='0' x2='0' y2='1'>
          <stop className='mh5-stone2' />
          <stop className='mh5-stone3' offset='1' />
        </linearGradient>
        <linearGradient id='mh5-base-right' x1='0' y1='0' x2='1' y2='1'>
          <stop className='mh5-stone3' />
          <stop className='mh5-stone4' offset='1' />
        </linearGradient>
        <linearGradient id='mh5-glass-top' x1='0' y1='0' x2='.8' y2='1'>
          <stop className='mh5-stone0' stopOpacity='.94' />
          <stop className='mh5-stone1' offset='.48' stopOpacity='.93' />
          <stop className='mh5-stone2' offset='1' stopOpacity='.85' />
        </linearGradient>
        <linearGradient id='mh5-arch-front' x1='.05' y1='0' x2='.9' y2='1'>
          <stop className='mh5-stone0' />
          <stop className='mh5-stone0' offset='.21' />
          <stop className='mh5-stone1' offset='.5' />
          <stop className='mh5-stone2' offset='1' />
        </linearGradient>
        <linearGradient id='mh5-arch-side' x1='0' y1='0' x2='.8' y2='1'>
          <stop className='mh5-stone1' />
          <stop className='mh5-stone2' offset='.42' />
          <stop className='mh5-stone3' offset='.8' />
          <stop className='mh5-stone4' offset='1' />
        </linearGradient>
        <linearGradient id='mh5-arch-interior' x1='0' y1='0' x2='.6' y2='1'>
          <stop className='mh5-stone3' />
          <stop className='mh5-stone1' offset='.6' />
          <stop className='mh5-stone2' offset='1' />
        </linearGradient>
      </defs>

      <ellipse cx='423' cy='193' rx='230' ry='186' fill='url(#mh5-aura)' />
      <ellipse
        cx='414'
        cy='351'
        rx='210'
        ry='47'
        transform='rotate(-3 414 351)'
        fill='url(#mh5-floor)'
      />

      <g className='mh5-plane-edge'>
        <path
          d='M212 254 L415 353 619 254 V266 Q619 269 613 272 L425 365 Q415 370 405 365 L218 272 Q212 269 212 266Z'
          fill='url(#mh5-base-left)'
        />
        <path
          d='M415 353 619 254 V266 Q619 269 613 272 L425 365 Q415 370 415 368Z'
          fill='url(#mh5-base-right)'
        />
        <path
          d='M219 247 404 154 Q415 148 426 154 L612 247 Q624 254 612 261 L426 354 Q415 360 404 354 L219 261 Q202 254 219 247Z'
          fill='url(#mh5-base-top)'
        />
        <path
          d='M239 225 415 137 591 225 V234 Q591 237 585 240 L425 320 Q415 325 405 320 L245 240 Q239 237 239 234Z'
          fill='url(#mh5-base-left)'
        />
        <path
          d='M415 313 591 225 V234 Q591 237 585 240 L425 320 Q415 325 415 324Z'
          fill='url(#mh5-base-right)'
        />
        <path
          d='M247 219 405 140 Q415 135 425 140 L583 219 Q598 226 583 233 L425 312 Q415 318 405 312 L247 233 Q231 226 247 219Z'
          fill='url(#mh5-glass-top)'
        />
        <path
          d='M255 226 415 146 575 226 415 306Z'
          className='mh5-plane-incise'
        />
        <path
          d='M247 233 405 312 Q415 318 425 312 L583 233'
          fill='none'
          stroke='var(--mh5-rim)'
          strokeWidth='1.8'
        />
      </g>

      <g className='mh5-wire' data-route-index='0' data-active='true'>
        <text className='mh5-route-name' x='12' y='81'>
          Chat
        </text>
        <circle className='mh5-port' cx='109' cy='77' r='3.8' />
        <path
          className='mh5-track'
          d='M114 77 C194 77 225 116 270 157 C326 207 344 209 413 246'
        />
        <path
          className='mh5-beam'
          pathLength='100'
          d='M114 77 C194 77 225 116 270 157 C326 207 344 209 413 246'
        />
      </g>
      <g className='mh5-wire' data-route-index='1' data-active='false'>
        <text className='mh5-route-name' x='12' y='139'>
          Responses
        </text>
        <circle className='mh5-port' cx='109' cy='135' r='3.8' />
        <path
          className='mh5-track'
          d='M114 135 C195 135 220 150 270 181 S353 214 413 246'
        />
        <path
          className='mh5-beam mh5-b2'
          pathLength='100'
          d='M114 135 C195 135 220 150 270 181 S353 214 413 246'
        />
      </g>
      <g className='mh5-wire' data-route-index='2' data-active='false'>
        <text className='mh5-route-name' x='12' y='197'>
          Claude
        </text>
        <circle className='mh5-port' cx='109' cy='193' r='3.8' />
        <path
          className='mh5-track'
          d='M114 193 C188 193 232 187 270 205 S353 223 413 246'
        />
        <path
          className='mh5-beam mh5-b3'
          pathLength='100'
          d='M114 193 C188 193 232 187 270 205 S353 223 413 246'
        />
      </g>
      <g className='mh5-wire' data-route-index='3' data-active='false'>
        <text className='mh5-route-name' x='12' y='255'>
          Gemini
        </text>
        <circle className='mh5-port' cx='109' cy='251' r='3.8' />
        <path
          className='mh5-track'
          d='M114 251 C194 251 225 221 270 230 S353 240 413 246'
        />
        <path
          className='mh5-beam mh5-b4'
          pathLength='100'
          d='M114 251 C194 251 225 221 270 230 S353 240 413 246'
        />
      </g>
      <ellipse
        cx='421'
        cy='248'
        rx='50'
        ry='18'
        transform='rotate(24 421 248)'
        fill='url(#mh5-floor)'
        opacity='.65'
      />
      <path
        className='mh5-track'
        d='M413 246 C451 264 466 272 510 294 L583 330'
      />
      <path
        className='mh5-beam mh5-output'
        pathLength='100'
        d='M413 246 C451 264 466 272 510 294 L583 330'
      />
      <circle className='mh5-port' cx='588' cy='332' r='4' />
      <text className='mh5-gateway-type' x='608' y='324' textAnchor='middle'>
        API
      </text>
      <g className='mh5-portal'>
        <g transform='matrix(.94 .40 0 1 336 39)' className='mh5-plane-edge'>
          <path
            transform='translate(16 -14)'
            d='M0 174 V87 C0 39 38 0 85 0 C132 0 170 39 170 87 V174 H139 V87 C139 57 115 32 85 32 C55 32 31 57 31 87 V174Z'
            fill='url(#mh5-arch-side)'
          />
          <path
            d='M85 0 C132 0 170 39 170 87 V174 L186 160 V73 C186 25 148 -14 101 -14 Z'
            fill='url(#mh5-arch-side)'
          />
          <path
            d='M31 174 V87 C31 57 55 32 85 32 L101 18 C71 18 47 43 47 73 V160 Z'
            fill='url(#mh5-arch-interior)'
          />
          <path
            d='M0 174 V87 C0 39 38 0 85 0 C132 0 170 39 170 87 V174 H139 V87 C139 57 115 32 85 32 C55 32 31 57 31 87 V174Z'
            fill='url(#mh5-arch-front)'
          />
          <path
            d='M2 172 V87 C2 40 39 2 85 2 C130 2 168 40 168 87 V172'
            fill='none'
            stroke='var(--mh5-rim)'
            strokeWidth='2.3'
            strokeLinecap='round'
          />
          <path
            d='M31 171 V87 C31 57 55 32 85 32 C115 32 139 57 139 87 V171'
            fill='none'
            stroke='var(--mh5-sculpture-line)'
            strokeWidth='.85'
          />
          <path
            d='M1 174 H31 M139 174 H170'
            stroke='var(--mh5-rim)'
            strokeWidth='1.6'
            fill='none'
          />
        </g>
      </g>
      <path
        d='M490 103 515 79 H544'
        fill='none'
        stroke='var(--mh5-track)'
        strokeWidth='.8'
      />
      <text className='mh5-gateway-type' x='548' y='76'>
        MEOWARCH
      </text>
      <text className='mh5-gateway-small' x='548' y='90'>
        GATEWAY
      </text>
    </svg>
  )
}
