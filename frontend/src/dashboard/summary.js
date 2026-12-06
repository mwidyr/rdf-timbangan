// Small pure helpers shared by Beranda and Monitoring.
export const pct = (part, whole) => (whole > 0 ? (part / whole) * 100 : null)
export const formatPct = (v) => (v == null ? '-' : `${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(v)}%`)

// Groups trend points by bucket, one value per series: [{bucket, values: {series: kg}, total}].
export function pivotTrend(points) {
  const by = new Map()
  for (const p of points) {
    if (!by.has(p.bucket)) by.set(p.bucket, { bucket: p.bucket, values: {}, total: 0 })
    const row = by.get(p.bucket)
    row.values[p.series] = (row.values[p.series] || 0) + p.net_kg
    row.total += p.net_kg
  }
  return [...by.values()].sort((a, b) => a.bucket.localeCompare(b.bucket))
}

export const seriesOf = (points) => [...new Set(points.map((p) => p.series))]

// Label for a bucket start date at the chosen granularity.
export function bucketLabel(bucket, granularity) {
  const [y, m, d] = bucket.split('-')
  if (granularity === 'year') return y
  if (granularity === 'month') return `${m}/${y}`
  if (granularity === 'week') return `Mgg ${d}/${m}`
  return `${d}/${m}`
}
