// Inline SVG icons so the UI needs no icon package and works offline on the plant LAN. The 2px stroke
// stays legible at 20px on the dark sidebar; the glyphs are chosen for the plant's own objects
// (truck, scale, factory, stock), not for a library look.
const PATHS = {
  home: <path d="M3 11l9-8 9 8M5 10v10h5v-6h4v6h5V10" />,
  monitor: <path d="M3 4h18v13H3zM8 21h8M12 17v4M6 13l4-4 3 3 5-5" />,
  receipt: <path d="M5 4h14v16H5zM8 2v4M16 2v4M5 9h14M9 14l2 2 4-4" />,
  factory: <path d="M3 21V9l6 4V9l6 4V5h3v16zM7 17h2M12 17h2" />,
  box: <path d="M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9" />,
  truck: <path d="M2 6h12v10H2zM14 10h4l4 3v3h-8M6 19a2 2 0 100-4 2 2 0 000 4zM17 19a2 2 0 100-4 2 2 0 000 4z" />,
  scale: <path d="M5 21h14M12 3v18M4 7h16M4 7l-2 6a3 3 0 006 0zM20 7l-2 6a3 3 0 006 0z" />,
  stock: <path d="M3 9l9-5 9 5v11H3zM8 20v-7h8v7" />,
  report: <path d="M6 3h9l4 4v14H6zM14 3v5h5M9 13h6M9 17h6" />,
  settings: <path d="M12 15a3 3 0 100-6 3 3 0 000 6zM19 12a7 7 0 00-.1-1.2l2-1.5-2-3.4-2.3 1a7 7 0 00-2-1.2L14.2 3h-4l-.4 2.7a7 7 0 00-2 1.2l-2.3-1-2 3.4 2 1.5a7 7 0 000 2.4l-2 1.5 2 3.4 2.3-1a7 7 0 002 1.2l.4 2.7h4l.4-2.7a7 7 0 002-1.2l2.3 1 2-3.4-2-1.5c.1-.4.1-.8.1-1.2z" />,
  approve: <path d="M12 3a9 9 0 100 18 9 9 0 000-18zM8 12l3 3 5-6" />,
  database: <path d="M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3zM4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6" />,
  target: <path d="M12 3a9 9 0 100 18 9 9 0 000-18zM12 7a5 5 0 100 10 5 5 0 000-10zM12 11a1 1 0 100 2 1 1 0 000-2z" />,
  users: <path d="M9 11a4 4 0 100-8 4 4 0 000 8zM2 21c0-4 3-7 7-7s7 3 7 7M17 4a4 4 0 010 7M22 21c0-3-1.5-5.5-4-6.5" />,
  upload: <path d="M12 16V4M7 9l5-5 5 5M4 16v4h16v-4" />,
  audit: <path d="M9 3h6l1 2h3v16H5V5h3zM9 13l2 2 4-4" />,
  user: <path d="M12 12a4 4 0 100-8 4 4 0 000 8zM4 21c0-4 3.5-7 8-7s8 3 8 7" />,
  tv: <path d="M3 5h18v12H3zM8 21h8M12 17v4" />,
  calendar: <path d="M4 5h16v16H4zM4 10h16M8 3v4M16 3v4" />,
  clock: <path d="M12 3a9 9 0 100 18 9 9 0 000-18zM12 7v5l3 2" />,
  menu: <path d="M3 6h18M3 12h18M3 18h18" />,
  chevron: <path d="M6 9l6 6 6-6" />,
  filter: <path d="M3 4h18l-7 9v6l-4 2v-8z" />,
  info: <path d="M12 3a9 9 0 100 18 9 9 0 000-18zM12 11v6M12 7.5v.5" />,
  eye: <path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 100 6 3 3 0 000-6z" />,
  eyeOff: <path d="M3 3l18 18M10.6 6.1A9.6 9.6 0 0112 6c6 0 10 6 10 6a17 17 0 01-3.2 3.8M6.6 6.7C3.8 8.5 2 12 2 12s4 7 10 7c1.6 0 3-.4 4.3-1M9.9 9.9a3 3 0 004.2 4.2" />,
  logout: <path d="M9 3H4v18h5M16 8l4 4-4 4M20 12H9" />,
  lock: <path d="M5 11h14v10H5zM8 11V7a4 4 0 018 0v4" />,
  sun: <path d="M12 8a4 4 0 100 8 4 4 0 000-8zM12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />,
  sunset: <path d="M7 17a5 5 0 0110 0M12 5v3M4.9 9.9l1.4 1.4M17.7 11.3l1.4-1.4M2 17h20M6 21h12" />,
  moon: <path d="M20 14.5A8 8 0 019.5 4 8 8 0 1020 14.5z" />,
  alert: <path d="M12 3l10 18H2zM12 10v5M12 18v.5" />,
  inbox: <path d="M3 13l3-8h12l3 8v6H3zM3 13h5l1 3h6l1-3h5" />,
  leaf: <path d="M20 4C9 4 4 9 4 16c0 1.5.3 2.8.8 4C6 14 9 11 13 9c-3 3-5 6-5.7 11.2 1 .5 2.3.8 3.7.8 7 0 9-7 9-17z" />,
  plus: <path d="M12 5v14M5 12h14" />,
  refresh: <path d="M20 11a8 8 0 00-14-4L4 9M4 4v5h5M4 13a8 8 0 0014 4l2-2M20 20v-5h-5" />,
}

export default function Icon({ name, size = 20, className = '', ...rest }) {
  return (
    <svg
      className={`icon ${className}`.trim()}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      {...rest}
    >
      {PATHS[name] || PATHS.info}
    </svg>
  )
}
