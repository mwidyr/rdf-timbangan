// What each master-data type looks like in the UI. `slug` matches /api/master/{slug}; `extras`
// are the type-specific columns (mirrors masterKinds in backend/internal/handlers/master.go).
export const ORIGIN_KINDS = [
  { value: 'kecamatan', label: 'Kecamatan' },
  { value: 'tps3r', label: 'TPS 3R' },
  { value: 'facility', label: 'Fasilitas' },
  { value: 'blacklist', label: 'Blacklist' },
]

export const PLANTS = [
  { value: 'msw', label: 'MSW' },
  { value: 'lfw', label: 'LFW' },
  { value: 'umum', label: 'Umum (hanya Gabungan)' },
]

export const OUTPUT_FLOWS = [
  { value: 'production', label: 'Produksi' },
  { value: 'residue', label: 'Residu' },
  { value: 'dual_process', label: 'Dual proses' },
  { value: 'movement', label: 'Pemindahan' },
]

export const KINDS = [
  { slug: 'regions', label: 'Wilayah', extras: [] },
  {
    slug: 'origins',
    label: 'Asal / Kecamatan',
    extras: [
      { name: 'region_id', label: 'Wilayah', type: 'region' },
      { name: 'kind', label: 'Jenis', type: 'enum', options: ORIGIN_KINDS, default: 'kecamatan' },
    ],
  },
  {
    slug: 'receipt-categories',
    label: 'Kategori Penerimaan',
    extras: [
      { name: 'counts_as_waste_in', label: 'Dihitung sampah masuk', type: 'bool' },
      { name: 'plant', label: 'Plant', type: 'enum', options: PLANTS, default: 'umum' },
    ],
  },
  {
    slug: 'output-categories',
    label: 'Kategori Produksi',
    extras: [
      { name: 'flow', label: 'Jenis alur', type: 'enum', options: OUTPUT_FLOWS, default: 'production' },
      { name: 'plant', label: 'Plant', type: 'enum', options: PLANTS, default: 'umum' },
    ],
  },
  { slug: 'vehicle-types', label: 'Tipe Kendaraan', extras: [] },
  { slug: 'drivers', label: 'Pengemudi', extras: [{ name: 'is_internal', label: 'Internal (KPI)', type: 'bool' }] },
  {
    slug: 'locations',
    label: 'Lokasi & Tujuan',
    extras: [
      { name: 'is_storage', label: 'Lokasi stok', type: 'bool' },
      { name: 'is_offtaker', label: 'Offtaker', type: 'bool' },
    ],
  },
  { slug: 'production-lines', label: 'Line Produksi', extras: [] },
]
