// Describes the three transaction tabs (Penerimaan, Produksi, Pengiriman) for the shared TxPage.
// A field's `name` is the API field. `master` fields are dropdowns filled from /api/master/{slug}.
import { formatKg, formatTon } from './format.js'
import { formatDate, formatTime, fromApiTime, nowLocalJakarta, toApiTime } from './time.js'

export const VERIFICATION = [
  { value: 'belum_diverifikasi', label: 'Belum diverifikasi' },
  { value: 'benar', label: 'Benar' },
  { value: 'beda', label: 'Beda' },
]

export const SHIFTS = [
  { value: 1, label: 'Shift 1 (08-16)' },
  { value: 2, label: 'Shift 2 (16-24)' },
  { value: 3, label: 'Shift 3 (00-08)' },
]

const common = {
  time: { name: 'time_in', label: 'Jam masuk', type: 'datetime', required: true },
  timeOut: { name: 'time_out', label: 'Jam keluar', type: 'datetime', required: true },
  weightIn: { name: 'weight_in_kg', label: 'Berat masuk (kg)', type: 'number', required: true },
  weightOut: { name: 'weight_out_kg', label: 'Berat keluar (kg)', type: 'number', required: true },
  note: { name: 'note', label: 'Keterangan (maks. 255 karakter)', type: 'textarea', maxLength: 255 },
  operatorIn: { name: 'operator_in', label: 'Petugas masuk', type: 'text', maxLength: 100 },
  operatorOut: { name: 'operator_out', label: 'Petugas keluar', type: 'text', maxLength: 100 },
}

const idOrNull = (v) => (v === '' || v == null ? null : Number(v))

export const RECEIPTS = {
  key: 'receipts',
  exportName: 'penerimaan',
  importKind: 'receipts',
  title: 'Penerimaan Sampah',
  endpoint: '/receipts/',
  kind: 'receipt',
  baseParams: {},
  masters: ['receipt-categories', 'vehicle-types', 'regions', 'origins', 'locations'],
  filters: [
    { name: 'category_id', label: 'Kategori', master: 'receipt-categories' },
    { name: 'region_id', label: 'Wilayah', master: 'regions' },
    { name: 'origin_id', label: 'Asal / Kecamatan', master: 'origins', dependsOnRegion: true },
  ],
  searchLabel: 'Cari plat / no. pintu',
  columns: [
    { key: 'time_in', sortable: true, label: 'Masuk', render: (r) => `${formatDate(r.tx_date)} ${formatTime(r.time_in)}` },
    { key: 'shift', sortable: true, label: 'Shift', render: (r) => r.shift },
    { key: 'category', sortable: true, label: 'Kategori', render: (r) => r.category },
    { key: 'plate_no', label: 'Plat', render: (r) => r.plate_no },
    { key: 'door_no', label: 'No. pintu', render: (r) => r.door_no },
    { key: 'region', label: 'Wilayah', render: (r) => r.region || '-' },
    { key: 'origin', label: 'Asal', render: (r) => r.origin || '-' },
    { key: 'weight_in_kg', label: 'Masuk (kg)', num: true, render: (r) => formatKg(r.weight_in_kg) },
    { key: 'weight_out_kg', label: 'Keluar (kg)', num: true, render: (r) => formatKg(r.weight_out_kg) },
    { key: 'net_kg', label: 'Netto (kg)', num: true, render: (r) => formatKg(r.net_kg) },
  ],
  fields: [
    { name: 'category_id', label: 'Kategori', type: 'select', master: 'receipt-categories', required: true },
    { name: 'vehicle_type_id', label: 'Tipe kendaraan', type: 'select', master: 'vehicle-types' },
    { name: 'plate_no', label: 'Plat kendaraan', type: 'text', required: true, maxLength: 20 },
    { name: 'door_no', label: 'No. pintu', type: 'text', maxLength: 20 },
    { name: 'region_id', label: 'Wilayah', type: 'select', master: 'regions' },
    { name: 'origin_id', label: 'Asal / Kecamatan', type: 'select', master: 'origins', dependsOnRegion: true },
    common.time,
    common.timeOut,
    common.weightIn,
    common.weightOut,
    { name: 'location_id', label: 'Lokasi tujuan', type: 'select', master: 'locations' },
    common.operatorIn,
    common.operatorOut,
    common.note,
  ],
  empty: () => ({
    category_id: '', vehicle_type_id: '', plate_no: '', door_no: '', region_id: '', origin_id: '', time_in: nowLocalJakarta(),
    time_out: nowLocalJakarta(), weight_in_kg: '', weight_out_kg: '', location_id: '', operator_in: '', operator_out: '', note: '',
  }),
  toForm: (r) => ({
    category_id: String(r.category_id), vehicle_type_id: r.vehicle_type_id ? String(r.vehicle_type_id) : '', plate_no: r.plate_no,
    door_no: r.door_no, region_id: r.region_id ? String(r.region_id) : '', origin_id: r.origin_id ? String(r.origin_id) : '',
    time_in: fromApiTime(r.time_in), time_out: fromApiTime(r.time_out), weight_in_kg: String(r.weight_in_kg),
    weight_out_kg: String(r.weight_out_kg), location_id: r.location_id ? String(r.location_id) : '',
    operator_in: r.operator_in, operator_out: r.operator_out, note: r.note,
  }),
  toBody: (f) => ({
    category_id: idOrNull(f.category_id) ?? 0, vehicle_type_id: idOrNull(f.vehicle_type_id), plate_no: f.plate_no, door_no: f.door_no,
    region_id: idOrNull(f.region_id), origin_id: idOrNull(f.origin_id), time_in: toApiTime(f.time_in), time_out: toApiTime(f.time_out),
    weight_in_kg: Number(f.weight_in_kg), weight_out_kg: Number(f.weight_out_kg), location_id: idOrNull(f.location_id),
    operator_in: f.operator_in, operator_out: f.operator_out, note: f.note,
  }),
}

const outputBase = {
  endpoint: '/outputs/',
  kind: 'output',
  searchLabel: 'Cari plat / no. struk',
  empty: (extra = {}) => ({
    category_id: '', plate_no: '', driver_id: '', location_id: '', line_id: '', time_in: nowLocalJakarta(), time_out: nowLocalJakarta(),
    weight_in_kg: '', weight_out_kg: '', receipt_no: '', shipper_name: '', operator_in: '', operator_out: '', note: '', ...extra,
  }),
  toForm: (r) => ({
    category_id: String(r.category_id), plate_no: r.plate_no, driver_id: r.driver_id ? String(r.driver_id) : '', location_id: String(r.location_id),
    line_id: r.line_id ? String(r.line_id) : '', time_in: fromApiTime(r.time_in), time_out: fromApiTime(r.time_out),
    weight_in_kg: String(r.weight_in_kg), weight_out_kg: String(r.weight_out_kg), receipt_no: r.receipt_no, shipper_name: r.shipper_name,
    operator_in: r.operator_in, operator_out: r.operator_out, note: r.note,
  }),
  toBody: (f) => ({
    category_id: idOrNull(f.category_id) ?? 0, plate_no: f.plate_no, driver_id: idOrNull(f.driver_id), location_id: idOrNull(f.location_id) ?? 0,
    line_id: idOrNull(f.line_id), time_in: toApiTime(f.time_in), time_out: toApiTime(f.time_out), weight_in_kg: Number(f.weight_in_kg),
    weight_out_kg: Number(f.weight_out_kg), receipt_no: f.receipt_no, shipper_name: f.shipper_name,
    operator_in: f.operator_in, operator_out: f.operator_out, note: f.note,
  }),
}

const outputColumns = (placeLabel) => [
  { key: 'time_in', sortable: true, label: 'Masuk', render: (r) => `${formatDate(r.tx_date)} ${formatTime(r.time_in)}` },
  { key: 'shift', sortable: true, label: 'Shift', render: (r) => r.shift },
  { key: 'category', sortable: true, label: 'Kategori', render: (r) => r.category },
  { key: 'plate_no', label: 'Plat', render: (r) => r.plate_no },
  { key: 'location', label: placeLabel, render: (r) => r.location },
  { key: 'line', label: 'Line', render: (r) => r.line || '-' },
  { key: 'weight_in_kg', label: 'Masuk (kg)', num: true, render: (r) => formatKg(r.weight_in_kg) },
  { key: 'weight_out_kg', label: 'Keluar (kg)', num: true, render: (r) => formatKg(r.weight_out_kg) },
  { key: 'net_kg', label: 'Netto (kg)', num: true, render: (r) => formatKg(r.net_kg) },
]

export const PRODUCTION = {
  ...outputBase,
  key: 'production',
  exportName: 'produksi',
  importKind: 'outputs',
  title: 'Produksi',
  baseParams: { kind: 'production' },
  masters: ['output-categories', 'drivers', 'locations', 'production-lines'],
  filters: [
    { name: 'category_id', label: 'Kategori', master: 'output-categories' },
    { name: 'line_id', label: 'Line', master: 'production-lines' },
    { name: 'location_id', label: 'Tujuan', master: 'locations', where: (m) => !m.is_offtaker },
  ],
  columns: outputColumns('Tujuan'),
  fields: [
    { name: 'category_id', label: 'Kategori', type: 'select', master: 'output-categories', required: true },
    { name: 'plate_no', label: 'Plat kendaraan', type: 'text', required: true, maxLength: 20 },
    { name: 'driver_id', label: 'Pengemudi', type: 'select', master: 'drivers' },
    { name: 'location_id', label: 'Lokasi tujuan', type: 'select', master: 'locations', required: true, where: (m) => !m.is_offtaker },
    { name: 'line_id', label: 'Line', type: 'select', master: 'production-lines' },
    common.time, common.timeOut, common.weightIn, common.weightOut,
    common.operatorIn, common.operatorOut, common.note,
  ],
}

export const DELIVERY = {
  ...outputBase,
  key: 'delivery',
  exportName: 'pengiriman',
  importKind: 'outputs',
  title: 'Pengiriman',
  baseParams: { kind: 'delivery' },
  masters: ['output-categories', 'drivers', 'locations', 'production-lines'],
  filters: [
    { name: 'category_id', label: 'Produk', master: 'output-categories' },
    { name: 'location_id', label: 'Offtaker', master: 'locations', where: (m) => m.is_offtaker },
  ],
  columns: outputColumns('Offtaker').concat([{ key: 'receipt_no', label: 'No. struk', render: (r) => r.receipt_no }]),
  fields: [
    { name: 'category_id', label: 'Produk', type: 'select', master: 'output-categories', required: true },
    { name: 'plate_no', label: 'Plat kendaraan', type: 'text', required: true, maxLength: 20 },
    { name: 'driver_id', label: 'Pengemudi', type: 'select', master: 'drivers' },
    { name: 'location_id', label: 'Offtaker', type: 'select', master: 'locations', required: true, where: (m) => m.is_offtaker },
    { name: 'receipt_no', label: 'No. struk', type: 'text', maxLength: 50 },
    { name: 'shipper_name', label: 'Nama ekspenditur', type: 'text', maxLength: 100 },
    { name: 'line_id', label: 'Line', type: 'select', master: 'production-lines' },
    common.time, common.timeOut, common.weightIn, common.weightOut,
    common.operatorIn, common.operatorOut, common.note,
  ],
}

export { formatTon }
