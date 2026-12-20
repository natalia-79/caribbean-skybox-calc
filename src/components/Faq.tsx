import { useState, type ReactNode } from 'react'

interface FaqItem {
  id: string
  question: string
  answer: ReactNode
}

const FAQS: FaqItem[] = [
  {
    id: 'landed-cost',
    question: 'How does LandedTT calculate the total landed cost?',
    answer: (
      <>
        <p>
          For each courier, LandedTT adds up everything you pay to get the package to your door:
        </p>
        <ol>
          <li>
            <strong>Freight and courier fees.</strong> The published weight rate, plus fuel
            surcharge, handling, insurance, brokerage, and any Tobago fee the courier lists.
          </li>
          <li>
            <strong>CIF (customs value).</strong> Item price + insurance (if paid) + freight,
            converted to TTD at the exchange rate shown in the calculator.
          </li>
          <li>
            <strong>Customs duty.</strong> CIF in TTD × the duty rate for your category.
          </li>
          <li>
            <strong>Online Purchase Tax (OPT).</strong> CIF in TTD × 7%, unless the category is
            exempt.
          </li>
          <li>
            <strong>VAT.</strong> (CIF + duty + OPT) in TTD × 12.5%, unless the category is exempt.
          </li>
        </ol>
        <p>
          Handling, brokerage, and local fees are courier charges, not customs charges, so they are
          added to the total but kept outside CIF. Couriers are ranked by the lowest complete
          published total.
        </p>
      </>
    ),
  },
  {
    id: 'opt',
    question: 'What is the 7% Online Purchase Tax (OPT), and when does it apply?',
    answer: (
      <p>
        OPT is a 7% tax on goods bought through an electronic transaction (online), imported into
        Trinidad &amp; Tobago by air, and consigned to a consumer. It is charged on the CIF value in
        TTD, not on the item price alone. Some categories are exempt, for example laptops, phones
        and tablets, and sporting or exercise equipment listed on the 2025 sporting equipment
        waiver.
      </p>
    ),
  },
  {
    id: 'category',
    question: 'How do I choose the right customs category?',
    answer: (
      <>
        <p>
          Pick the category that best describes your item under{' '}
          <strong>What are you ordering?</strong> If you are unsure, tap <strong>Not sure?</strong>{' '}
          next to it, type the item (for example &ldquo;dumbbells&rdquo; or &ldquo;sneakers&rdquo;),
          and tap <strong>Use this category</strong>.
        </p>
        <p>
          Exercise and fitness equipment has its own categories. Dumbbells, kettlebells, barbells,
          weight plates, foam rollers, skipping ropes and punching bags are on the 2025 sporting
          equipment waiver, so they use <strong>Exercise equipment (duty &amp; tax waived)</strong>{' '}
          at 0% duty, 0% OPT and 0% VAT. Treadmills, exercise bikes, weight benches, yoga mats and
          resistance bands use <strong>Exercise &amp; fitness equipment</strong> at 20% duty, 7% OPT
          and 12.5% VAT. Customs makes the final classification.
        </p>
      </>
    ),
  },
  {
    id: 'volumetric',
    question: 'What is the difference between actual weight and volumetric weight?',
    answer: (
      <>
        <p>
          Actual weight is what the package weighs on a scale. Volumetric (dimensional) weight
          estimates weight from the size of the box, commonly length × width × height in inches ÷
          139. Bulky, light items such as gym benches, yoga mats, exercise balls and treadmills can
          have a volumetric weight higher than their actual weight.
        </p>
        <p>
          Several couriers, including Jetpak, Swiftbox and aeropost, publish that they charge on
          actual weight. Trinebox publishes that it bills the greater of actual and dimensional
          weight, and eZone and Jet Box note that dimensional weight may apply. LandedTT calculates
          from the weight you enter, so for a bulky item enter the higher of the two weights if your
          courier uses dimensional weight.
        </p>
      </>
    ),
  },
  {
    id: 'pre-alert',
    question: 'What is a pre-alert, and why do some couriers charge more without one?',
    answer: (
      <p>
        A pre-alert tells your courier that a package is on its way to your Miami address, usually
        with the tracking number and invoice. It helps the courier match the package to your account
        and prepare customs paperwork. aeropost publishes a service charge of USD 2.99 + VAT per
        shipment when the package is pre-alerted and USD 4.99 + VAT when it is not, and Swiftbox
        notes faster clearance with a pre-alert. Open <strong>More options</strong> in the
        calculator and use the <strong>Package is pre-alerted</strong> switch to compare both cases.
      </p>
    ),
  },
  {
    id: 'estimates',
    question: 'Why are these figures estimates, and why might my courier invoice differ?',
    answer: (
      <ul>
        <li>Couriers may re-weigh or re-measure the package, including dimensional weight.</li>
        <li>Customs may classify the item differently or use a different exchange rate.</li>
        <li>
          Storage, redelivery, oversized or hazmat handling, TV inspection, and items valued over
          USD 2,500 can add fees.
        </li>
        <li>Courier rates and fees change over time, and some fees are not published.</li>
        <li>Tobago delivery fees are not published by every courier.</li>
      </ul>
    ),
  },
]

export function Faq() {
  const [openIds, setOpenIds] = useState<string[]>(FAQS[0] ? [FAQS[0].id] : [])

  function toggle(id: string) {
    setOpenIds((current) =>
      current.includes(id) ? current.filter((item) => item !== id) : [...current, id],
    )
  }

  return (
    <section className="faq wrap" id="faq" aria-labelledby="faq-title">
      <div className="section-head">
        <p className="eyebrow">Help &amp; answers</p>
        <h2 id="faq-title">Frequently asked questions</h2>
        <p>
          Straight answers about landed cost, customs charges, categories, and courier fees for
          Trinidad &amp; Tobago skybox shoppers.
        </p>
      </div>
      <div className="faq-list">
        {FAQS.map((item) => {
          const open = openIds.includes(item.id)
          return (
            <div key={item.id} className={open ? 'faq-item open' : 'faq-item'}>
              <h3>
                <button
                  type="button"
                  className="faq-question"
                  aria-expanded={open}
                  aria-controls={'faq-panel-' + item.id}
                  id={'faq-button-' + item.id}
                  onClick={() => toggle(item.id)}
                >
                  <span>{item.question}</span>
                  <span className="faq-icon" aria-hidden="true">
                    {open ? '\u2212' : '+'}
                  </span>
                </button>
              </h3>
              <div
                className="faq-answer"
                id={'faq-panel-' + item.id}
                role="region"
                aria-labelledby={'faq-button-' + item.id}
                hidden={!open}
              >
                {item.answer}
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}
