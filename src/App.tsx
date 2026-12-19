import { useEffect, useMemo, useState } from 'react'
import { CalculatorForm } from './components/CalculatorForm'
import { CompareTable } from './components/CompareTable'
import { Directory } from './components/Directory'
import { Footer } from './components/Footer'
import { Header } from './components/Header'
import { ResultsList } from './components/ResultsList'
import { compareViaApi, type EngineSource } from './engine/api'
import { compareCouriers } from './engine/calculator'
import type { CalculatorInputs, ComparisonResult } from './engine/types'
import { inputsFromSearch, searchFromInputs, shareUrl } from './engine/urlState'
import './App.css'

type Section = 'calculator' | 'directory' | 'compare'

export default function App() {
  const [inputs, setInputs] = useState<CalculatorInputs>(() =>
    inputsFromSearch(typeof window === 'undefined' ? '' : window.location.search),
  )
  const [section, setSection] = useState<Section>('calculator')
  const [copied, setCopied] = useState(false)
  const browserResult = useMemo(() => compareCouriers(inputs), [inputs])
  const [apiResult, setApiResult] = useState<ComparisonResult | null>(null)
  const result = apiResult ?? browserResult
  const engineSource: EngineSource = apiResult ? 'rate-engine' : 'browser'

  useEffect(() => {
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      compareViaApi(inputs, controller.signal).then((remote) => {
        if (!controller.signal.aborted) setApiResult(remote)
      })
    }, 150)
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [inputs])
  const winner = result.ranked.find((quote) => !quote.incomplete) ?? result.ranked[0]

  useEffect(() => {
    const next = `${window.location.pathname}?${searchFromInputs(inputs)}#${section}`
    window.history.replaceState(null, '', next)
  }, [inputs, section])

  function navigate(next: Section) {
    setSection(next)
    document.getElementById(next)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  async function copyLink() {
    const url = shareUrl(inputs)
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
          <p className="eyebrow">Trinidad & Tobago · verified 19 Dec 2026</p>
          <h1>Compare skybox couriers and see the real landed cost.</h1>
          <p className="lede">
            Rank Miami skybox options by estimated total in TTD and USD, using published courier
            rates and the official CIF, Duty, Online Purchase Tax, and VAT formulas.
          </p>
        </section>

        <section className="calc-layout wrap">
          <CalculatorForm
            inputs={inputs}
            onChange={setInputs}
            onCopyLink={copyLink}
            copied={copied}
          />
          <ResultsList result={result} />
        </section>

        <p className="engine-source wrap" data-engine={engineSource}>
          {engineSource === 'rate-engine'
            ? 'Quotes calculated by the LandedTT rate engine API.'
            : 'Quotes calculated in your browser.'}
        </p>

        <Directory />
        <CompareTable />
      </main>
      {winner ? (
        <div className="mobile-bar">
          <div>
            <small>Lowest complete published total</small>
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
