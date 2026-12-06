// Single source of truth for the sidebar and route guards. A tab a role may not use is not shown
// and its route redirects; the API enforces the same rule with a 403 (docs/08-pages-and-navigation.md).
export const PM = 'plant_manager'
export const PH = 'plant_head'
export const WA = 'weighing_admin'
export const VW = 'viewer'

const ALL = [PM, PH, WA, VW]
const OPERATIONS = [PM, PH, WA]

// `milestone` says which milestone of docs/10-implementation-plan.md makes the page real. Until
// then the page is a clearly marked placeholder; none may remain at release.
export const TABS = [
  { key: 'beranda', icon: 'home', label: 'Beranda', path: '/', roles: ALL, milestone: 'M4' },
  { key: 'monitoring', icon: 'monitor', label: 'Monitoring', path: '/monitoring', roles: ALL, milestone: 'M4' },
  { key: 'penerimaan', icon: 'receipt', label: 'Penerimaan Sampah', path: '/penerimaan', roles: OPERATIONS, milestone: 'M2' },
  { key: 'produksi', icon: 'box', label: 'Produksi', path: '/produksi', roles: OPERATIONS, milestone: 'M2' },
  { key: 'pengiriman', icon: 'truck', label: 'Pengiriman', path: '/pengiriman', roles: OPERATIONS, milestone: 'M2' },
  { key: 'timbangan', icon: 'scale', label: 'Timbangan', path: '/timbangan', roles: OPERATIONS, milestone: 'M2' },
  { key: 'stok', icon: 'stock', label: 'Stok', path: '/stok', roles: ALL, milestone: 'M5' },
  // Reports for Admin Timbangan are "per setting" in the client doc (open question Q5): off by default.
  { key: 'laporan', icon: 'report', label: 'Laporan', path: '/laporan', roles: [PM, PH], milestone: 'M7' },
  { key: 'persetujuan', icon: 'approve', label: 'Menunggu Persetujuan', path: '/persetujuan', roles: OPERATIONS, milestone: 'M6' },
]

// Everyone who logs in gets Pengaturan, because every account needs "Profil Saya" to change its own
// password. The other sub-pages are role-limited.
export const SETTINGS = [
  { key: 'master', icon: 'database', label: 'Master Data', path: '/pengaturan/master', roles: [PM, PH], milestone: 'M1' },
  { key: 'target', icon: 'target', label: 'Target', path: '/pengaturan/target', roles: [PM, PH], milestone: 'M5' },
  { key: 'pengguna', icon: 'users', label: 'Pengguna', path: '/pengaturan/pengguna', roles: [PM], milestone: 'M0' },
  { key: 'impor', icon: 'upload', label: 'Impor Excel', path: '/pengaturan/impor', roles: [PM, PH], milestone: 'M3' },
  { key: 'audit', icon: 'audit', label: 'Audit Log', path: '/pengaturan/audit', roles: [PM, PH], milestone: 'M7' },
  { key: 'profil', icon: 'user', label: 'Profil Saya', path: '/pengaturan/profil', roles: ALL, milestone: 'M0' },
  { key: 'videotron', icon: 'tv', label: 'Layar Videotron', path: '/pengaturan/videotron', roles: [PM], milestone: 'M8' },
]

export const can = (item, role) => item.roles.includes(role)
export const visibleTabs = (role) => TABS.filter((t) => can(t, role))
export const visibleSettings = (role) => SETTINGS.filter((t) => can(t, role))
export const allowedPaths = (role) => [...visibleTabs(role), ...visibleSettings(role)].map((t) => t.path)
