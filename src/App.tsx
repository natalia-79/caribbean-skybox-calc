import { useEffect, useMemo, useRef, useState } from 'react'
import { About } from './components/About'
import { CalculatorForm } from './components/CalculatorForm'
import { CompareTable } from './components/CompareTable'
import { Directory } from './components/Directory'
import { Faq } from './components/Faq'
import { Footer } from './components/Footer'
import { Header, type Section } from './components/Header'
import { ResultsList } from './components/ResultsList'
import { compareViaApi, type EngineSource } from './engine/api'
import { compareCouriers, defaultInputs } from './engine/calculator'
import type { CalculatorInputs, ComparisonResult } from './engine/types'
import { inputsFromSearch, searchFromInputs, shareUrl } from './engine/urlState'
import './App.css'

const SECTIONS: Section[] = ['calculator', 'directory', 'compare', 'faq', 'about']

function sectionFromHash(): Section {
  if (typeof window === 'undefined') return 'calculator'
  const hash = window.location.hash.replace('#', '') as Section
  return SECTIONS.includes(hash) ? hash : 'calculator'
}

function parsePositive(text: string): number | null {
  if (text.trim() === '') return null
  const value = Number(text)
  return Number.isFinite(value) && value > 0 ? value : null
}

function initialTexts(): { value: string; weight: string } {
  if (typeof window === 'undefined') {
    const defaults = defaultInputs()
    return { value: String(defaults.itemValueUsd), weight: String(defaults.weightLb) }
  }
  const params = new URLSearchParams(window.location.search)
  const inputs = inputsFromSearch(window.location.search)
  // A shared link that was cleared keeps its empty fields after reload.
  return {
    value: params.has('value') && params.get('value') === '' ? '' : String(inputs.itemValueUsd),
    weight: params.has('weight') && params.get('weight') === '' ? '' : String(inputs.weightLb),
  }
}

export default function App() {
  const [inputs, setInputs] = useState<CalculatorInputs>(() =>
    inputsFromSearch(typeof window === 'undefined' ? '' : window.location.search),
  )
  const [texts, setTexts] = useState(initialTexts)
  const [section, setSection] = useState<Section>(sectionFromHash)
  const [copied, setCopied] = useState(false)
  const [helperResetKey, setHelperResetKey] = useState(0)
  // The floating mobile summary would otherwise cover the package form on phones,
  // so it only appears once the form has scrolled out of view.
  const [formInView, setFormInView] = useState(true)
  const layoutRef = useRef<HTMLElement>(null)

  const valueNumber = parsePositive(texts.value)
  const weightNumber = parsePositive(texts.weight)
  const ready = valueNumber != null && weightNumber != null

  const effectiveInputs = useMemo<CalculatorInputs>(
    () => ({
      ...inputs,
      itemValueUsd: valueNumber ?? 0,
      weightLb: weightNumber ?? 0,
    }),
    [inputs, valueNumber, weightNumber],
  )

  const browserResult = useMemo(() => compareCouriers(effectiveInputs), [effectiveInputs])
  const [apiResult, setApiResult] = useState<ComparisonResult | null>(null)
  const result = (ready ? apiResult : null) ?? browserResult
  const engineSource: EngineSource = apiResult ? 'rate-engine' : 'browser'

  useEffect(() => {
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      compareViaApi(effectiveInputs, controller.signal).then((remote) => {
        if (!controller.signal.aborted) setApiResult(remote)
      })
    }, 150)
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [effectiveInputs, ready])

  useEffect(() => {
    const form = layoutRef.current?.querySelector('.form-panel')
    if (!form || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver(
      ([entry]) => setFormInView(entry?.isIntersecting ?? false),
      {
        rootMargin: '0px 0px -72px 0px',
      },
    )
    observer.observe(form)
    return () => observer.disconnect()
  }, [])

  const winner = ready
    ? (result.ranked.find((quote) => !quote.incomplete) ?? result.ranked[0])
    : undefined

  useEffect(() => {
    const params = new URLSearchParams(searchFromInputs(effectiveInputs))
    if (valueNumber == null) params.set('value', '')
    if (weightNumber == null) params.set('weight', '')
    const next = window.location.pathname + '?' + params.toString() + '#' + section
    window.history.replaceState(null, '', next)
  }, [effectiveInputs, section, valueNumber, weightNumber])

  function navigate(next: Section) {
    setSection(next)
    document.getElementById(next)?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
  }

  function setValueText(text: string) {
    setTexts((current) => ({ ...current, value: text }))
  }

  function setWeightText(text: string) {
    setTexts((current) => ({ ...current, weight: text }))
  }

  function clearCalculator() {
    const defaults = defaultInputs()
    setTexts({ value: '', weight: '' })
    setInputs({
      ...defaults,
      itemValueUsd: 0,
      weightLb: 0,
    })
    setHelperResetKey((key) => key + 1)
    setCopied(false)
    document.getElementById('item-price')?.focus()
  }

  async function copyLink() {
    const url = shareUrl(effectiveInputs)
    try {
      await navigator.clipboard.writeText(url)
    } catch {
      window.prompt('Copy this calculation link', url)
    }
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1800)
  }

  return (
    <div className="app-shell">
      <Header section={section} onNavigate={navigate} />
      <main>
        <section className="hero wrap" id="calculator">
          <p className="eyebrow">Trinidad & Tobago &middot; verified 19 Dec 2026</p>
          <h1>Compare T&amp;T skybox shipping costs in seconds.</h1>
          <p className="lede">
            Rank 13 Trinidad &amp; Tobago skybox couriers by total landed cost in TTD and USD —
            freight, customs duty, 7% OPT, and VAT included — before you order.
          </p>
          <ol className="how-it-works" aria-label="How it works">
            <li>
              <span className="step-num" aria-hidden="true">
                1
              </span>
              <span>Enter price &amp; weight</span>
            </li>
            <li>
              <span className="step-num" aria-hidden="true">
                2
              </span>
              <span>Pick what you&rsquo;re buying</span>
            </li>
            <li>
              <span className="step-num" aria-hidden="true">
                3
              </span>
              <span>Compare total cost in TTD</span>
            </li>
          </ol>
        </section>

        <section className="calc-layout wrap" ref={layoutRef}>
          <CalculatorForm
            inputs={inputs}
            valueText={texts.value}
            weightText={texts.weight}
            onValueText={setValueText}
            onWeightText={setWeightText}
            onChange={setInputs}
            onClear={clearCalculator}
            onCopyLink={copyLink}
            copied={copied}
            helperResetKey={helperResetKey}
          />
          <ResultsList result={result} ready={ready} />
        </section>

        <p className="engine-source wrap" data-engine={engineSource}>
          {engineSource === 'rate-engine'
            ? 'Quotes calculated by the LandedTT rate engine API.'
            : 'Quotes calculated in your browser.'}
        </p>

        <Directory />
        <CompareTable />
        <Faq />
        <About />
      </main>
      {winner ? (
        <div
          className={formInView ? 'mobile-bar is-hidden' : 'mobile-bar'}
          aria-hidden={formInView}
        >
          <div>
            <small>Cheapest total</small>
            <strong>{winner.officialName}</strong>
          </div>
          <b>
            TT$
            {winner.grandTotalTtd?.toLocaleString('en-TT', {
              minimumFractionDigits: 2,
              maximumFractionDigits: 2,
            })}
          </b>
        </div>
      ) : null}
      <Footer />
    </div>
  )
}
