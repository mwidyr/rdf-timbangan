// Time helpers. The plant is in Jakarta (UTC+7, no daylight saving) and the API speaks RFC 3339, so
// the form's <input type="datetime-local"> value is sent with an explicit +07:00 offset instead of
// trusting the browser's own time zone.
const OFFSET = '+07:00'
const ZONE = 'Asia/Jakarta'

// "2026-11-12T14:20" -> "2026-11-12T14:20:00+07:00"
export const toApiTime = (local) => (local ? `${local}:00${OFFSET}` : '')

// RFC 3339 -> "2026-11-12T14:20" in Jakarta time, for a datetime-local input.
export function fromApiTime(iso) {
  if (!iso) return ''
  const p = new Intl.DateTimeFormat('en-CA', {
    timeZone: ZONE, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(iso))
  const get = (t) => p.find((x) => x.type === t).value
  return `${get('year')}-${get('month')}-${get('day')}T${get('hour')}:${get('minute')}`
}

export const formatTime = (iso) => (iso ? fromApiTime(iso).slice(11) : '')

// "2026-11-12" -> "12/11/2026"
export const formatDate = (d) => (d ? d.split('-').reverse().join('/') : '')

export const formatDateTime = (iso) => {
  const l = fromApiTime(iso)
  return l ? `${formatDate(l.slice(0, 10))} ${l.slice(11)}` : ''
}

// Today's date in Jakarta as YYYY-MM-DD.
export const todayJakarta = (now = new Date()) =>
  new Intl.DateTimeFormat('en-CA', { timeZone: ZONE, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)

// Current Jakarta time for a datetime-local input.
export const nowLocalJakarta = (now = new Date()) => fromApiTime(now.toISOString())
