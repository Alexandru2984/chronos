import { render, screen } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import LoginPage from '../src/pages/LoginPage'
import { AuthProvider } from '../src/lib/auth'

describe('LoginPage', () => {
  it('renders sign in form', () => {
    render(<MemoryRouter><AuthProvider><LoginPage /></AuthProvider></MemoryRouter>)
    expect(screen.getByText(/Sign in to simulate/i)).toBeInTheDocument()
  })
})
