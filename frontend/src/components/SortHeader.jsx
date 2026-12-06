// Column header that sorts the list on the server. Click order: ascending, descending, back to the
// default (newest first). `sort` is { key, dir } or null.
export function nextSort(sort, key) {
  if (!sort || sort.key !== key) return { key, dir: 'asc' }
  return sort.dir === 'asc' ? { key, dir: 'desc' } : null
}

export default function SortHeader({ label, sortKey, sort, onSort, className }) {
  const active = sort?.key === sortKey
  const ariaSort = active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'
  return (
    <th className={className} aria-sort={ariaSort}>
      <button type="button" className="sort-btn" onClick={() => onSort(nextSort(sort, sortKey))} title={`Urutkan berdasarkan ${label}`}>
        {label}
        <span aria-hidden="true" className={'sort-mark' + (active ? ' on' : '')}>
          {active ? (sort.dir === 'asc' ? '▲' : '▼') : '↕'}
        </span>
      </button>
    </th>
  )
}
