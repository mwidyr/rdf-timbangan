import { useId, useMemo, useRef, useState } from 'react'

// A dropdown the user can type into to narrow a long list (categories, origins, regions). It keeps the
// plain-select contract: `value` is an id as a string and onChange receives the new id ('' = empty).
export default function SearchSelect({ id, label, options, value, onChange, required, invalid }) {
  const listId = useId()
  const inputRef = useRef(null)
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)

  const selected = options.find((o) => String(o.id) === String(value))
  const emptyLabel = required ? '(pilih)' : '(kosong)'
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase()
    const hits = q ? options.filter((o) => o.name.toLowerCase().includes(q)) : options
    return q ? hits : [{ id: '', name: emptyLabel, empty: true }, ...hits]
  }, [options, query, emptyLabel])

  const close = () => {
    setOpen(false)
    setQuery('')
  }
  const choose = (o) => {
    onChange(String(o.id))
    close()
  }
  const onKeyDown = (e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setOpen(true)
      setActive((a) => Math.min(Math.max(a + (e.key === 'ArrowDown' ? 1 : -1), 0), shown.length - 1))
    } else if (e.key === 'Enter' && open) {
      e.preventDefault() // Enter picks the highlighted entry, it must not submit the form
      if (shown[active]) choose(shown[active])
    } else if (e.key === 'Escape') {
      close()
    }
  }

  return (
    <span className="search-select">
      <input
        ref={inputRef}
        id={id}
        type="text"
        role="combobox"
        aria-label={label}
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-invalid={invalid}
        aria-required={required || undefined}
        autoComplete="off"
        placeholder={emptyLabel}
        value={open ? query : selected?.name ?? ''}
        onFocus={() => {
          setOpen(true)
          setActive(0)
        }}
        onBlur={close}
        onChange={(e) => {
          setQuery(e.target.value)
          setOpen(true)
          setActive(0)
        }}
        onKeyDown={onKeyDown}
      />
      {open && (
        <ul id={listId} role="listbox" aria-label={`Pilihan ${label}`} className="search-options">
          {shown.length === 0 && <li className="muted search-none">Tidak ada yang cocok</li>}
          {shown.map((o, i) => (
            <li
              key={o.id === '' ? 'empty' : o.id}
              role="option"
              aria-selected={String(o.id) === String(value)}
              className={(i === active ? 'active ' : '') + (o.empty ? 'muted' : '')}
              onMouseDown={(e) => {
                e.preventDefault() // keep focus in the input so blur does not close the list first
                choose(o)
              }}
              onMouseEnter={() => setActive(i)}
            >
              {o.name}
            </li>
          ))}
        </ul>
      )}
    </span>
  )
}
