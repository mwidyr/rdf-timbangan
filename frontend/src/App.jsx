import { Navigate, Route, Routes } from 'react-router-dom'
import { useAuth } from './auth.jsx'
import Layout from './components/Layout.jsx'
import Placeholder from './components/Placeholder.jsx'
import { SETTINGS, TABS, can } from './nav.js'
import Approvals from './pages/Approvals.jsx'
import AuditLog from './pages/AuditLog.jsx'
import Beranda from './pages/Beranda.jsx'
import ImportExcel from './pages/ImportExcel.jsx'
import Laporan from './pages/Laporan.jsx'
import Login from './pages/Login.jsx'
import MasterData from './pages/MasterData.jsx'
import Monitoring from './pages/Monitoring.jsx'
import Profile from './pages/Profile.jsx'
import TVScreen from './pages/TVScreen.jsx'
import Stock from './pages/Stock.jsx'
import Targets from './pages/Targets.jsx'
import TxPage from './pages/TxPage.jsx'
import VideotronSettings from './pages/VideotronSettings.jsx'
import Users from './pages/Users.jsx'
import Weighings from './pages/Weighings.jsx'
import { DELIVERY, PRODUCTION, RECEIPTS } from './txConfigs.js'

// Pages that are already real. Every other tab renders a marked placeholder until its milestone.
const REAL_PAGES = {
  beranda: <Beranda />,
  monitoring: <Monitoring />,
  stok: <Stock />,
  persetujuan: <Approvals />,
  laporan: <Laporan />,
  audit: <AuditLog />,
  target: <Targets />,
  pengguna: <Users />,
  profil: <Profile />,
  videotron: <VideotronSettings />,
  master: <MasterData />,
  impor: <ImportExcel />,
  penerimaan: <TxPage config={RECEIPTS} />,
  produksi: <TxPage config={PRODUCTION} />,
  pengiriman: <TxPage config={DELIVERY} />,
  timbangan: <Weighings />,
}

function Guarded({ item }) {
  const { user } = useAuth()
  if (!can(item, user.role)) return <Navigate to="/" replace />
  return REAL_PAGES[item.key] || <Placeholder title={item.label} milestone={item.milestone} />
}

function Protected() {
  const { user, loading } = useAuth()
  if (loading) return <p className="muted" style={{ padding: 24 }}>Memuat...</p>
  if (!user) return <Navigate to="/login" replace />
  return <Layout />
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      {/* Videotron screens are public and read-only: the token in the link is their only credential. */}
      <Route path="/tv/:slug" element={<TVScreen />} />
      <Route element={<Protected />}>
        {[...TABS, ...SETTINGS].map((item) => (
          <Route key={item.key} path={item.path} element={<Guarded item={item} />} />
        ))}
        <Route path="/pengaturan" element={<Navigate to="/pengaturan/profil" replace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
