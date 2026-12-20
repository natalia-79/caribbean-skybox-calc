import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { findCategoryMatches, HELPER_EXAMPLES, type HelperMatch } from '../engine/categoryHelper'

interface CategoryHelperProps {
  onApply: (match: HelperMatch) => void
  /** Changing this value closes the helper and clears its search (used by Clear). */
}

export function CategoryHelper({ onApply }: CategoryHelperProps) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [applied, setApplied] = useState<string | null>(null)
  const panelId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const matches = useMemo(() => findCategoryMatches(query), [query])

  useEffect(() => {
    if (open) inputRef.current?.focus()
  }, [open])

  function apply(match: HelperMatch) {
    onApply(match)
    setOpen(false)
    setQuery('')
    setApplied(match.custom ? 'Custom duty / OPT / VAT (' + match.item + ')' : match.category)
    triggerRef.current?.focus()
  }

  return (
    <div className="category-helper">
      <button
        ref={triggerRef}
        type="button"
        className="helper-trigger"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => {
          setOpen((value) => !value)
          setApplied(null)
        }}
      >
        {open ? 'Hide helper' : 'Not sure?'}
      </button>
      {applied && !open ? (
        <p className="helper-applied" role="status">
          Category set to {applied}.
        </p>
      ) : null}

      {open ? (
        <div
          className="helper-panel"
          id={panelId}
          role="region"
          aria-label="Category helper"
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              setOpen(false)
              triggerRef.current?.focus()
            }
          }}
        >
          <label className="helper-search">
            What are you shipping?
            <input
              ref={inputRef}
              type="search"
              placeholder="e.g. dumbbells, treadmill, yoga mat"
              value={query}
              autoComplete="off"
              onChange={(event) => setQuery(event.target.value)}
            />
          </label>

          <div className="helper-chips" role="group" aria-label="Example items">
            {HELPER_EXAMPLES.map((example) => (
              <button
                key={example}
                type="button"
                className={query === example ? 'chip active' : 'chip'}
                onClick={() => setQuery(example)}
              >
                {example}
              </button>
            ))}
          </div>

          <div className="helper-results" aria-live="polite">
            {query.trim() === '' ? (
              <p className="hint">
                Type an item or tap an example to see its T&amp;T customs category and rates.
              </p>
            ) : matches.length === 0 ? (
              <p className="hint">
                No match for &ldquo;{query.trim()}&rdquo;. Try a simpler word, or choose Custom duty
                / OPT / VAT if you know the rates.
              </p>
            ) : (
              matches.map((match, index) => (
                <article
                  key={match.category + match.dutyPct + match.optPct + match.vatPct}
                  className={index === 0 ? 'helper-match best' : 'helper-match'}
                >
                  <p className="helper-match-label">
                    {index === 0 ? 'Best match' : 'Also possible'} for {match.item.toLowerCase()}
                  </p>
                  <strong className="helper-match-category">
                    {match.custom ? 'Custom duty / OPT / VAT' : match.category}
                  </strong>
                  {match.custom ? <small>Closest listed category: {match.category}</small> : null}
                  <p className="helper-why">{match.why}</p>
                  <p className="tax-pills">
                    <span>Duty {match.dutyPct}%</span>
                    <span>OPT {match.optPct}%</span>
                    <span>VAT {match.vatPct}%</span>
                  </p>
                  <button type="button" className="primary helper-use" onClick={() => apply(match)}>
                    Use this category
                  </button>
                </article>
              ))
            )}
          </div>
        </div>
      ) : null}
    </div>
  )
}
