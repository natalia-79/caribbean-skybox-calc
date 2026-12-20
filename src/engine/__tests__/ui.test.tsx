// @vitest-environment jsdom
import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import App from '../../App'
import { EXERCISE_CATEGORY, EXERCISE_WAIVED_CATEGORY } from '../categoryHelper'

afterEach(() => {
  cleanup()
  window.history.replaceState(null, '', '/')
})

function priceInput() {
  return screen.getByLabelText('Item price (USD)') as HTMLInputElement
}

function weightInput() {
  return screen.getByLabelText('Weight (lbs)') as HTMLInputElement
}

function categorySelect() {
  return screen.getByLabelText('What are you ordering?') as HTMLSelectElement
}

describe('calculator UI', () => {
  it('shows ranked couriers by default and clears them with the Clear button', () => {
    render(<App />)
    expect(priceInput().value).toBe('80')
    expect(document.querySelectorAll('.quote-card').length).toBeGreaterThan(0)

    fireEvent.change(priceInput(), { target: { value: '150' } })
    fireEvent.change(categorySelect(), { target: { value: EXERCISE_CATEGORY } })
    fireEvent.click(screen.getByRole('button', { name: 'Tobago' }))

    fireEvent.click(screen.getByRole('button', { name: /Clear/ }))

    expect(priceInput().value).toBe('')
    expect(weightInput().value).toBe('')
    expect(categorySelect().value).toBe('Clothing / apparel')
    expect(screen.getByRole('button', { name: 'Trinidad' })).toHaveAttribute('aria-pressed', 'true')
    expect(
      screen.getByText('Enter an item price and weight to compare T&T skybox couriers.'),
    ).toBeInTheDocument()
    expect(document.querySelectorAll('.quote-card')).toHaveLength(0)
    expect(document.body.textContent).not.toMatch(/NaN/)

    fireEvent.change(priceInput(), { target: { value: '60' } })
    fireEvent.change(weightInput(), { target: { value: '3' } })
    expect(document.querySelectorAll('.quote-card').length).toBeGreaterThan(0)
  })

  it('keeps advanced options collapsed until More options is opened', () => {
    render(<App />)
    const details = screen.getAllByText('More options')[0]!.closest('details') as HTMLDetailsElement
    expect(details.open).toBe(false)
  })

  it('finds dumbbells in the category helper and applies the category', () => {
    render(<App />)
    fireEvent.click(screen.getByRole('button', { name: 'Not sure?' }))
    const helper = screen.getByRole('region', { name: 'Category helper' })
    fireEvent.change(within(helper).getByLabelText('What are you shipping?'), {
      target: { value: 'dumbbells' },
    })
    expect(within(helper).getByText(EXERCISE_WAIVED_CATEGORY)).toBeInTheDocument()
    fireEvent.click(within(helper).getAllByRole('button', { name: 'Use this category' })[0]!)
    expect(categorySelect().value).toBe(EXERCISE_WAIVED_CATEGORY)
    expect(screen.queryByRole('region', { name: 'Category helper' })).not.toBeInTheDocument()
  })

  it('applies a helper example chip for a treadmill', () => {
    render(<App />)
    fireEvent.click(screen.getByRole('button', { name: 'Not sure?' }))
    const helper = screen.getByRole('region', { name: 'Category helper' })
    fireEvent.click(within(helper).getByRole('button', { name: 'treadmill' }))
    expect(within(helper).getByText(EXERCISE_CATEGORY)).toBeInTheDocument()
    fireEvent.click(within(helper).getAllByRole('button', { name: 'Use this category' })[0]!)
    expect(categorySelect().value).toBe(EXERCISE_CATEGORY)
  })

  it('closes the category helper when the calculator is cleared', () => {
    render(<App />)
    fireEvent.click(screen.getByRole('button', { name: 'Not sure?' }))
    expect(screen.getByRole('region', { name: 'Category helper' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Clear/ }))
    expect(screen.queryByRole('region', { name: 'Category helper' })).not.toBeInTheDocument()
  })

  it('shows the cheapest courier and expands cost breakdowns on request', () => {
    render(<App />)
    expect(screen.getByText('Cheapest')).toBeInTheDocument()
    const toggles = screen.getAllByRole('button', { name: /See cost breakdown/ })
    expect(toggles.length).toBeGreaterThan(0)
    fireEvent.click(toggles[0]!)
    expect(screen.getByRole('button', { name: /Hide cost breakdown/ })).toBeInTheDocument()
  })

  it('shows the three how-it-works steps', () => {
    render(<App />)
    const steps = within(screen.getByRole('list', { name: 'How it works' })).getAllByRole(
      'listitem',
    )
    expect(steps).toHaveLength(3)
  })

  it('has FAQ and About tabs with accordion answers and the creator credit', () => {
    render(<App />)
    const nav = screen.getByRole('navigation', { name: 'Primary' })
    expect(within(nav).getByRole('button', { name: 'FAQ' })).toBeInTheDocument()
    fireEvent.click(within(nav).getByRole('button', { name: 'About' }))

    const faq = document.getElementById('faq') as HTMLElement
    const question = within(faq).getByRole('button', { name: /Online Purchase Tax/ })
    expect(question).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(question)
    expect(question).toHaveAttribute('aria-expanded', 'true')
    expect(
      within(faq).getByRole('button', { name: /actual weight and volumetric/ }),
    ).toBeInTheDocument()
    expect(within(faq).getByRole('button', { name: /pre-alert/ })).toBeInTheDocument()

    const about = document.getElementById('about') as HTMLElement
    expect(within(about).getAllByText(/Natalia/).length).toBeGreaterThan(0)
    expect(within(about).getByRole('link', { name: 'Natalia on GitHub' })).toHaveAttribute(
      'href',
      'https://github.com/natalia-79',
    )
    expect(about.textContent).not.toMatch(/portfolio|proficiency|resume/i)
  })
})
