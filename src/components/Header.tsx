export type Section = 'calculator' | 'directory' | 'compare' | 'faq' | 'about'

interface HeaderProps {
  section: Section
  onNavigate: (section: Section) => void
}

const TABS: Array<{ id: Section; label: string }> = [
  { id: 'calculator', label: 'Calculator' },
  { id: 'directory', label: 'Couriers' },
  { id: 'compare', label: 'Compare' },
  { id: 'faq', label: 'FAQ' },
  { id: 'about', label: 'About' },
]

export function Header({ section, onNavigate }: HeaderProps) {
  return (
    <header className="site-header">
      <div className="wrap header-inner">
        <a className="brand" href="#calculator" onClick={() => onNavigate('calculator')}>
          <span className="brand-mark" aria-hidden="true">
            TT
          </span>
          <span>
            <strong>LandedTT</strong>
            <small>Skybox rates & landed cost</small>
          </span>
        </a>
        <nav className="nav" aria-label="Primary">
          {TABS.map((tab) => (
            <button
              key={tab.id}
              type="button"
              className={section === tab.id ? 'active' : ''}
              aria-current={section === tab.id ? 'true' : undefined}
              onClick={() => onNavigate(tab.id)}
            >
              {tab.label}
            </button>
          ))}
        </nav>
      </div>
    </header>
  )
}
