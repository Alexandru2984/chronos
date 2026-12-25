/** @type {import('tailwindcss').Config} */
export default {
  darkMode: 'class',
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        cosmos: {
          50: '#eef4ff',
          100: '#dbe7ff',
          200: '#bfd4ff',
          300: '#93b6ff',
          400: '#608eff',
          500: '#3b66f5',
          600: '#2646eb',
          700: '#1e35d8',
          800: '#1f2daf',
          900: '#1e2c8a',
          950: '#10173a',
        },
      },
    },
  },
  plugins: [],
};
