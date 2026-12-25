/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        ink: '#111827',
        sand: '#f6f1e8',
        accent: '#0f766e',
        accent2: '#b45309',
      }
    },
  },
  plugins: [],
}
