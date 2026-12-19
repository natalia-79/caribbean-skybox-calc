interface HeaderProps {
  section: 'calculator' | 'directory' | 'compare'
  onNavigate: (section: 'calculator' | 'directory' | 'compare') => void
}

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
          <button
            className={section === 'calculator' ? 'active' : ''}
            onClick={() => onNavigate('calculator')}
          >
            Calculator
          </button>
          <button
            className={section === 'directory' ? 'active' : ''}
            onClick={() => onNavigate('directory')}
          >
            Directory
          </button>
          <button
            className={section === 'compare' ? 'active' : ''}
            onClick={() => onNavigate('compare')}
          >
            Compare
          </button>
        </nav>
      </div>
    </header>
  )
}
