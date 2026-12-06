import { useAuth } from '../auth.jsx'
import { PH, PM } from '../nav.js'

export const PLANT_OPTIONS = [
  { value: 'msw', label: 'MSW' },
  { value: 'lfw', label: 'LFW' },
  { value: 'gabungan', label: 'Gabungan' },
]

// Plant filter for Pengawas and SPV. The filter is shared by Beranda and Monitoring, so both pages
// show this control: a plant picked on one page never filters the other one unseen.
export default function PlantSwitch({ value, onChange }) {
  const { user } = useAuth()
  if (user.role !== PM && user.role !== PH) return null
  return (
    <div className="plant-switch" role="group" aria-label="Plant">
      <span>Plant</span>
      {PLANT_OPTIONS.map((p) => (
        <button key={p.value} type="button" className={value === p.value ? 'active' : 'btn-secondary'} aria-pressed={value === p.value} onClick={() => onChange(p.value)}>
          {p.label}
        </button>
      ))}
    </div>
  )
}
