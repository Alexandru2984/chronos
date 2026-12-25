/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        brand: { 50:'#eef7ff',100:'#d9edff',200:'#bce0ff',300:'#8ecdff',400:'#59b0ff',500:'#338dff',600:'#1a6af5',700:'#1454e1',800:'#1745b6',900:'#193d8f',950:'#142757' }
      }
    },
  },
  plugins: [],
}
