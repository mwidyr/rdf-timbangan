const nf = (digits) => new Intl.NumberFormat('id-ID', { minimumFractionDigits: digits, maximumFractionDigits: digits })
const kgFmt = nf(0)
const tonFmt = nf(2)

export const formatKg = (kg) => (kg == null ? '' : kgFmt.format(kg))
// Weights are stored in kg; the dashboard and summaries show tons with two decimals.
export const formatTon = (kg) => (kg == null ? '' : tonFmt.format(kg / 1000))
