import dlh from '../assets/logos/dlh.png'
import upst from '../assets/logos/upst.png'
import k3 from '../assets/logos/k3.png'

// Order follows the client's request: DLH, UPST, K3. The UPST mark and the DLH lettering are dark,
// so on a navy ground (the TV header) the logos sit on a white plate.
const LOGOS = [
  { src: dlh, alt: 'Logo Dinas Lingkungan Hidup Provinsi DKI Jakarta' },
  { src: upst, alt: 'Logo Unit Pengelola Sampah Terpadu' },
  { src: k3, alt: 'Logo K3' },
]

export default function Logos({ className = '' }) {
  return (
    <div className={('logos ' + className).trim()}>
      {LOGOS.map((l) => (
        <img key={l.src} src={l.src} alt={l.alt} draggable="false" />
      ))}
    </div>
  )
}
