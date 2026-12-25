import { render, screen } from '@testing-library/react'
import Login from '../Login'

test('renders login', () => {
  render(<Login onAuth={() => {}} />)
  expect(screen.getByText('Chronos Login')).toBeTruthy()
})
