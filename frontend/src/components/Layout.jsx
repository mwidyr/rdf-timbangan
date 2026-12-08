import { useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from '../auth.jsx'
import { visibleSettings, visibleTabs } from '../nav.js'
import { ROLE_LABELS } from '../text.js'
import Icon from './Icon.jsx'
import Logos from './Logos.jsx'
import { useBadge } from './useBadge.js'

const TITLES = {
  '/': ['BERANDA', 'Ringkasan Operasional Hari Ini per Shift'],
  '/monitoring': ['DASHBOARD OPERASIONAL RDF PLANT BANTARGEBANG', 'MONITORING PENERIMAAN SAMPAH, PRODUKSI DAN PENGIRIMAN'],
}

function Item({ item, badge = 0 }) {
  return (
    <NavLink to={item.path} end={item.path === '/'} className={({ isActive }) => 'nav-link' + (isActive ? ' active' : '')}>
      <Icon name={item.icon || 'info'} />
      <span>{item.label}</span>
      {badge > 0 && <span className="badge" aria-label={`${badge} permohonan`}>{badge}</span>}
    </NavLink>
  )
}

const jakarta = (opts) => new Date().toLocaleString('id-ID', { timeZone: 'Asia/Jakarta', ...opts })

export default function Layout() {
  const { user, logout } = useAuth()
  const { pathname } = useLocation()
  const tabs = visibleTabs(user.role)
  const settings = visibleSettings(user.role)
  const hasApprovals = tabs.some((t) => t.key === 'persetujuan')
  const badge = useBadge(hasApprovals)
  const settingsOpen = pathname.startsWith('/pengaturan')
  const [navOpen, setNavOpen] = useState(false)
  const [, tick] = useState(0)
  const menuBtn = useRef(null)
  const sidebarRef = useRef(null)

  useEffect(() => {
    const t = setInterval(() => tick((n) => n + 1), 1000)
    return () => clearInterval(t)
  }, [])
  useEffect(() => setNavOpen(false), [pathname])

  // The phone sidebar is a sheet: Escape closes it and focus goes back to the button that opened it.
  useEffect(() => {
    if (!navOpen) return undefined
    const onKey = (e) => {
      if (e.key === 'Escape') {
        setNavOpen(false)
        menuBtn.current?.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    sidebarRef.current?.querySelector('a, button')?.focus()
    return () => document.removeEventListener('keydown', onKey)
  }, [navOpen])

  const all = [...tabs, ...settings]
  const current = all.find((t) => t.path === pathname)
  const [title, subtitle] = TITLES[pathname] || [(current?.label || 'Pengaturan').toUpperCase(), 'RDF Plant Bantargebang']

  return (
    <div className={'shell' + (navOpen ? ' nav-open' : '')}>
      <aside className="sidebar" id="sidebar" ref={sidebarRef}>
        <div className="brand">
          <Icon name="leaf" size={40} />
          <div>
            <strong>RDF PLANT</strong>
            <span>BANTARGEBANG</span>
          </div>
        </div>
        <nav aria-label="Menu utama">
          {tabs.map((t) => (
            <Item key={t.key} item={t} badge={t.key === 'persetujuan' ? badge : 0} />
          ))}
          <div className={'nav-group' + (settingsOpen ? ' open' : '')}>
            <NavLink to={settings[0].path} className={'nav-link' + (settingsOpen ? ' active' : '')}>
              <Icon name="settings" />
              <span>Pengaturan</span>
            </NavLink>
            {settingsOpen && (
              <div className="nav-sub" aria-label="Sub-menu pengaturan">
                {settings.map((s) => (
                  <Item key={s.key} item={s} />
                ))}
              </div>
            )}
          </div>
        </nav>
        <div id="sidebar-filter" />
      </aside>
      {navOpen && <div className="scrim" onClick={() => setNavOpen(false)} aria-hidden="true" />}
      <div className="main">
        <header className="topbar">
          <button type="button" className="icon-btn" ref={menuBtn} aria-label="Menu" aria-controls="sidebar" aria-expanded={navOpen} onClick={() => setNavOpen((o) => !o)}>
            <Icon name="menu" size={24} />
          </button>
          <Logos className="logos-top" />
          <div className="page-title">
            <div className="title">{title}</div>
            <span>{subtitle}</span>
          </div>
          <div className="top-meta">
            <div className="meta-item">
              <Icon name="calendar" size={26} />
              <div>
                <strong>{jakarta({ day: '2-digit', month: 'long', year: 'numeric' })}</strong>
                <span>{jakarta({ weekday: 'long' })}</span>
              </div>
            </div>
            <div className="meta-item">
              <Icon name="clock" size={26} />
              <strong>{new Date().toLocaleTimeString('en-GB', { timeZone: 'Asia/Jakarta', hour12: false })} WIB</strong>
            </div>
            <div className="meta-item who">
              <Icon name="user" size={30} />
              <div>
                <span className="name">{user.full_name}</span>
                <span className="role">{ROLE_LABELS[user.role] || user.role}</span>
              </div>
            </div>
            <button type="button" className="btn-secondary with-icon" onClick={logout}>
              <Icon name="logout" size={16} /> Keluar
            </button>
          </div>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
