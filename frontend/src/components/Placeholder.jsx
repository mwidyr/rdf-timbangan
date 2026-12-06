// Marks a page that is planned but not built yet. Development aid only: docs/10-implementation-plan.md
// requires that no placeholder remains at release.
export default function Placeholder({ title, milestone }) {
  return (
    <section className="page">
      <h1>{title}</h1>
      <div className="placeholder" role="status">
        Halaman ini belum dikerjakan (rencana: milestone {milestone}).
      </div>
    </section>
  )
}
