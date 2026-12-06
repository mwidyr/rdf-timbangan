// Period shortcuts of the Laporan page. Each returns [from, to] as YYYY-MM-DD, ending at `today`
// (a Jakarta date string); the week starts on Monday.
const toIso = (d) => d.toISOString().slice(0, 10)
const parse = (s) => new Date(`${s}T00:00:00Z`)

export const PERIODS = [
  { key: 'day', label: 'Hari ini' },
  { key: 'week', label: 'Minggu ini' },
  { key: 'month', label: 'Bulan ini' },
  { key: 'year', label: 'Tahun ini' },
]

export function periodRange(key, today) {
  const t = parse(today)
  switch (key) {
    case 'week': {
      const back = (t.getUTCDay() + 6) % 7 // Monday = 0
      return [toIso(new Date(t.getTime() - back * 86400000)), today]
    }
    case 'month':
      return [`${today.slice(0, 7)}-01`, today]
    case 'year':
      return [`${today.slice(0, 4)}-01-01`, today]
    default:
      return [today, today]
  }
}
