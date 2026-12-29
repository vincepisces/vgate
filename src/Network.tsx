export function Network({
  christmas = false,
  newYear,
}: {
  christmas?: boolean;
  newYear?: number;
}) {
  return (
    <svg
      className="network"
      viewBox="0 0 620 240"
      aria-hidden="true"
      fill="none"
    >
      <defs>
        <linearGradient id="top" x2=".85" y2="1">
          <stop stopColor="#bfe5ff" />
          <stop offset=".49" stopColor="#5fa5ff" />
          <stop offset="1" stopColor="#3064f7" />
        </linearGradient>
        <linearGradient id="face">
          <stop stopColor="#628aff" />
          <stop offset=".48" stopColor="#295bf2" />
          <stop offset=".52" stopColor="#113cc6" />
          <stop offset="1" stopColor="#316cfa" />
        </linearGradient>
        <linearGradient id="rim">
          <stop stopColor="#c3d7ff" />
          <stop offset=".5" stopColor="#acc8ff" />
          <stop offset=".55" stopColor="#82a7f4" />
          <stop offset="1" stopColor="#b3d3ff" />
        </linearGradient>
        <pattern id="grid" width="80" height="40" patternUnits="userSpaceOnUse">
          <path
            d="M0 0L80 40M0 40L80 0"
            stroke="#548af0"
            strokeWidth=".7"
            opacity=".2"
          />
        </pattern>
        <g id="plate">
          <path
            fill="url(#face)"
            d="M-86 0v16q0 5 8 9l67 33q11 6 22 0l67-33q8-4 8-9V0Z"
          />
          <path
            fill="url(#top)"
            stroke="#9bdfff"
            d="M-80 -6l69-34q11-5 22 0L80-6q12 6 0 12L11 40q-11 6-22 0L-80 6q-12-6 0-12Z"
          />
          <path
            d="M-72 17l23 11"
            stroke="#8dfaff"
            strokeLinecap="round"
            strokeWidth="3"
          />
          <path
            d="M24 37l20-10"
            stroke="#80c2ff"
            strokeDasharray="1.5 3"
            strokeWidth="5"
          />
          <circle cx="65" cy="17" r="2.3" fill="#70faff" />
          <circle cx="73" cy="13" r="2.3" fill="#dafbff" />
        </g>
        <g id="node">
          <path d="M-14 0v12l14 7 14-7V0" fill="url(#face)" />
          <path d="M-14 0L0-7 14 0 0 7Z" fill="url(#top)" stroke="#c7eaff" />
        </g>
        <g id="pin">
          <ellipse rx="9" ry="5" fill="white" stroke="#89b2ff" />
          <ellipse rx="4.5" ry="2.5" fill="#437dff" />
        </g>
        <filter id="shadow" x="-50%" y="-80%" width="200%" height="300%">
          <feGaussianBlur stdDeviation="13" />
        </filter>
      </defs>
      <rect width="620" height="240" fill="url(#grid)" />
      <g stroke="#8db2ff" strokeWidth="1.5" strokeLinejoin="round">
        <path d="M0 189l137-68 72 36 263-131 160 80M186-8l333 167 120-60M67 218l139-69m204 10 151 75M67 61l104 52 61-30 137 68 117-58 146 73" />
        <path
          strokeDasharray="5 5"
          d="M145 12l145 73m158-8 158-80M207 240l158-79m12 4 175-87"
        />
      </g>
      <path
        d="M94 201l166-83 74 37 197-99 87 44"
        stroke="#417fff"
        strokeWidth="2"
      />
      <use href="#pin" x="171" y="113" />
      <use href="#pin" x="472" y="26" />
      <use href="#pin" x="519" y="159" />
      <use href="#pin" x="429" y="191" />
      <use href="#node" x="153" y="154" />
      <use href="#node" x="532" y="42" />
      {!christmas && !newYear && <use href="#node" x="231" y="56" />}
      <g transform="translate(354 86)">
        <ellipse
          rx="104"
          ry="43"
          cy="80"
          fill="#2968ed"
          opacity=".32"
          filter="url(#shadow)"
        />
        <path
          d="M-102 62v8q0 5 9 10l82 41q11 5 22 0l82-41q9-4 9-10V62Z"
          fill="url(#rim)"
        />
        <path
          d="M-96 56l85-42q11-6 22 0l85 42q13 6 0 13L11 111q-11 6-22 0l-85-42q-13-7 0-13Z"
          fill="#eef7ff"
          stroke="white"
          strokeWidth="2"
        />
        <use href="#plate" y="46" />
        <use href="#plate" y="23" />
        <use href="#plate" />
        <path d="M-72 0L0-36 72 0 0 36Z" stroke="white" opacity=".45" />
        <g transform="matrix(.94 .47 -.94 .47 0 0)">
          <path d="M-24-17h14L1 5 12-17h13L5 19h-9Z" fill="white" />
        </g>
      </g>
      {christmas && <Christmas />}
      {newYear && <NewYear year={newYear} />}
    </svg>
  );
}

function Christmas() {
  return (
    <g strokeLinejoin="round">
      <defs>
        <linearGradient id="velvet" x2=".95" y2=".3">
          <stop stopColor="#ff7663" />
          <stop offset=".48" stopColor="#f43d50" />
          <stop offset="1" stopColor="#b71540" />
        </linearGradient>
        <linearGradient id="fir">
          <stop stopColor="#52dbba" />
          <stop offset="1" stopColor="#078470" />
        </linearGradient>
        <g id="flake" stroke="white" strokeWidth="2.2" strokeLinecap="round">
          {[0, 60, 120].map((a) => (
            <path
              key={a}
              transform={`rotate(${a})`}
              d="M0 -11V11M-3 -8L0 -5 3 -8M-3 8L0 5 3 8"
            />
          ))}
        </g>
        <path
          id="star"
          fill="#ffbf37"
          stroke="#fff2b8"
          strokeWidth="1.6"
          d="M0-11L3-3 11-3 5 2 7 10 0 6-7 10-5 2-11-3-3-3Z"
        />
      </defs>
      <g transform="translate(487 144)">
        <ellipse rx="43" ry="16" cy="16" fill="#f0f9ff" />
        <path stroke="#966549" strokeWidth="10" d="M0 17V0" />
        {[
          [0, 1],
          [-22, 0.8],
          [-41, 0.57],
        ].map(([y, s]) => (
          <g key={y} transform={`translate(0 ${y}) scale(${s})`}>
            <path d="M0-58L-37-2Q0 19 37-2Z" fill="url(#fir)" />
            <path
              d="M-36-3Q0 17 36-3"
              stroke="white"
              strokeWidth="5"
              strokeLinecap="round"
            />
          </g>
        ))}
        <use href="#star" y="-78" />
        <circle cx="-10" cy="-49" r="4" fill="#ffce43" />
        <circle cx="11" cy="-30" r="4" fill="#ff5050" />
        <circle cx="-16" cy="-14" r="4" fill="#ff5050" />
        <circle cx="18" cy="-6" r="4" fill="#ffce43" />
      </g>
      <g transform="translate(300 63) rotate(-22)">
        <path
          fill="url(#velvet)"
          d="M-40 0Q-39-60-79-15Q-70-62-25-51Q2-45 39 0Z"
        />
        <path fill="#c31d40" d="M-40 0Q-43-33-53-34Q-30-30-25 0Z" />
        <circle
          cx="-78"
          cy="-12"
          r="12"
          fill="white"
          stroke="#d7e7ff"
          strokeWidth="2"
        />
        <path
          stroke="#c6ddff"
          strokeWidth="2"
          fill="white"
          d="M-40-10Q0-19 41-7Q50-4 44 10Q41 15 34 13Q0 2-39 11Q-49 12-48 0Q-48-8-40-10Z"
        />
      </g>
      <g transform="translate(215 169)">
        <path fill="url(#velvet)" d="M-23-21L0-32 23-21V7L0 18-23 7Z" />
        <path fill="#ff7771" d="M-25-22L0-34 25-22 0-10Z" />
        <path
          stroke="#ffda66"
          strokeWidth="5"
          d="M-12 12V-16L12-28M12 12V-16L-12-28M0-22C-24-27-9-46 0-22C23-25 11-45 0-22Z"
        />
      </g>
      <g className="snow">
        {[
          [124, 72, 1],
          [185, 36, 0.8],
          [173, 195, 0.7],
          [397, 38, 0.82],
          [548, 103, 1],
          [565, 195, 0.7],
          [294, 186, 0.65],
          [451, 177, 0.55],
        ].map(([x, y, s]) => (
          <use
            key={x}
            href="#flake"
            transform={`translate(${x} ${y}) scale(${s})`}
          />
        ))}
        {Array.from({ length: 42 }, (_, i) => (
          <circle
            key={i}
            fill="#fff"
            cx={90 + ((i * 73) % 524)}
            cy={22 + ((i * i * 17) % 192)}
            r={1 + (i % 3) * 0.7}
          />
        ))}
      </g>
    </g>
  );
}

function NewYear({ year }: { year: number }) {
  return (
    <g>
      <defs>
        <linearGradient id="gold" x2="0" y2="1">
          <stop stopColor="#fff8bf" />
          <stop offset=".6" stopColor="#ffc948" />
          <stop offset="1" stopColor="#ff9844" />
        </linearGradient>
        <g id="burst" strokeLinecap="round">
          {Array.from({ length: 18 }, (_, i) => (
            <g key={i} transform={`rotate(${20 * i})`}>
              <path
                d={i % 2 ? "M0 -9v-9" : "M0 -13v-16"}
                stroke="currentColor"
                strokeWidth="3"
              />
              <circle cy={i % 2 ? -26 : -38} r="2.2" fill="white" />
            </g>
          ))}
          <circle r="4" fill="#fff4be" />
        </g>
      </defs>
      <g className="fireworks">
        <use href="#burst" x="223" y="60" color="#fa8352" />
        <use
          href="#burst"
          transform="translate(507 75) scale(1.35)"
          color="#ffbf35"
        />
        <use
          href="#burst"
          transform="translate(436 34) scale(.62)"
          color="#9870ff"
        />
        <use
          href="#burst"
          transform="translate(556 164) scale(.67)"
          color="#ed639e"
        />
      </g>
      <g transform="translate(245 160) rotate(-10)">
        <text
          textAnchor="middle"
          y="5"
          fontSize="48"
          fontWeight="900"
          letterSpacing="-2"
          stroke="#93501d"
          strokeLinejoin="round"
          strokeWidth="4"
          fill="#e57e35"
        >
          {year}
        </text>
        <text
          textAnchor="middle"
          fontSize="48"
          fontWeight="900"
          letterSpacing="-2"
          stroke="white"
          strokeWidth="4"
          paintOrder="stroke"
          fill="url(#gold)"
        >
          {year}
        </text>
      </g>
    </g>
  );
}
