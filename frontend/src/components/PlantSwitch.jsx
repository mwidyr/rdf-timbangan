import { useAuth } from '../auth.jsx'
import { PH, PM } from '../nav.js'

export const PLANT_OPTIONS = [
  { value: 'msw', label: 'MSW' },
  { value: 'lfw', label: 'LFW' },
  { value: 'gabungan', label: 'Gabungan' },
]

// Plant filter for Pengawas and SPV. The filter is shared by Beranda and Monitoring, so both pages
// show this control: a plant picked on one page never filters the other one unseen.
//
// Beranda also passes `regions` ({ active, onToggle }) for its "Penerimaan Wilayah" tab. That tab is
// a view, not a plant, so it never touches the shared filter. Every role may open it, which is why the
// control then renders for the other roles too (with "Ringkasan" in place of the plant buttons).
export default function PlantSwitch({ value, onChange, regions }) {
  const { user } = useAuth()
  const picksPlant = user.role === PM || user.role === PH
  if (!picksPlant && !regions) return null
  const plantActive = (v) => value === v && !regions?.active
  return (
    <div className="plant-switch" role="group" aria-label="Plant">
      <span>Plant</span>
      {picksPlant ? (
        PLANT_OPTIONS.map((p) => (
          <button key={p.value} type="button" className={plantActive(p.value) ? 'active' : 'btn-secondary'} aria-pressed={plantActive(p.value)} onClick={() => onChange(p.value)}>
            {p.label}
          </button>
        ))
      ) : (
        <button type="button" className={regions.active ? 'btn-secondary' : 'active'} aria-pressed={!regions.active} onClick={() => regions.onToggle(false)}>
          Ringkasan
        </button>
      )}
      {regions && (
        <button type="button" className={regions.active ? 'active' : 'btn-secondary'} aria-pressed={regions.active} onClick={() => regions.onToggle(true)}>
          Penerimaan Wilayah
        </button>
      )}
    </div>
  )
}
