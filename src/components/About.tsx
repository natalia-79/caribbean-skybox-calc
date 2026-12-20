export function About() {
  return (
    <section className="about wrap" id="about" aria-labelledby="about-title">
      <div className="section-head">
        <p className="eyebrow">About LandedTT</p>
        <h2 id="about-title">Made in Trinidad &amp; Tobago, for online shoppers here</h2>
      </div>
      <div className="about-card">
        <div className="about-avatar" aria-hidden="true">
          N
        </div>
        <div className="about-body">
          <h3>Hi, I&rsquo;m Natalia</h3>
          <p>
            I&rsquo;m Natalia (<span className="about-handle">natalia-79</span>), based in Trinidad
            &amp; Tobago, and I created LandedTT.
          </p>
          <p>
            Shopping online from T&amp;T usually means guessing. The price on the store page is only
            the start: freight, customs duty, the 7% Online Purchase Tax and VAT are added before
            the package reaches you, and every skybox courier charges a little differently. I built
            LandedTT so anyone shopping online from T&amp;T can see the real landed cost across
            skybox couriers before ordering, without surprise fees or confusing customs math.
          </p>
          <p>
            Every courier rate, fee and customs category comes from published courier and government
            sources, and anything a courier does not publish is shown as &ldquo;Not published&rdquo;
            instead of guessed. Figures are estimates, and your courier&rsquo;s final invoice and
            the Customs assessment are always the final word.
          </p>
          <a
            className="primary about-link"
            href="https://github.com/natalia-79"
            target="_blank"
            rel="noreferrer"
          >
            Natalia on GitHub
          </a>
        </div>
      </div>
    </section>
  )
}
