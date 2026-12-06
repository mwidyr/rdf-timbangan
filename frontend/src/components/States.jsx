import Icon from './Icon.jsx'

// Loading, empty, and error views shared by the dashboard pages. Each one says what is happening
// and, when the user can act, which action fixes it.
export function SkeletonCards({ count = 4 }) {
  return (
    <div className="cards four" aria-busy="true">
      <span className="sr-only" role="status">Memuat...</span>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="kpi skeleton-card" aria-hidden="true">
          <div className="sk sk-line w40" />
          <div className="sk sk-block" />
        </div>
      ))}
    </div>
  )
}

export function SkeletonTable({ rows = 4 }) {
  return (
    <div className="card" aria-hidden="true">
      {Array.from({ length: rows }, (_, i) => <div key={i} className="sk sk-row" />)}
    </div>
  )
}

export function EmptyState({ title, hint, children }) {
  return (
    <div className="empty-state">
      <Icon name="inbox" size={32} />
      <strong>{title}</strong>
      {hint && <span>{hint}</span>}
      {children}
    </div>
  )
}

export function ErrorBanner({ message, stale, onRetry }) {
  return (
    <div className="error-banner" role="alert">
      <Icon name="alert" size={20} />
      <span>{message}{stale ? ' Menampilkan data terakhir.' : ''}</span>
      {onRetry && <button type="button" className="btn-secondary" onClick={onRetry}>Coba lagi</button>}
    </div>
  )
}
