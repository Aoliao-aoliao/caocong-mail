/** @type {import('tailwindcss').Config} */

// Palette and shape tokens mirror proton.me: a single saturated purple on a
// near-white canvas, with headings and body copy sharing the same very dark
// purple instead of a neutral gray.
export default {
  darkMode: 'class',
  content: [
    './index.html',
    './src/**/*.{vue,js,ts,jsx,tsx}',
  ],
  theme: {
    extend: {
      fontFamily: {
        // proton.me's "ProtonSans" is Inter; self-hosted in style.css.
        sans: [
          'Inter', 'InterFallback', '-apple-system', 'BlinkMacSystemFont',
          'Segoe UI', 'Roboto', 'Helvetica Neue', 'Arial', 'Noto Sans SC',
          'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'sans-serif',
          'Apple Color Emoji', 'Segoe UI Emoji',
        ],
        // Latin headline face, standing in for proton.me's ABC Arizona Flare.
        // Chinese falls through to the sans stack via the :lang() override in
        // style.css, since this family has no CJK coverage.
        display: [
          'Alegreya Sans', 'AlegreyaSansFallback', 'Optima', 'Segoe UI',
          'Helvetica Neue', 'Arial', 'sans-serif',
        ],
        mono: [
          'ui-monospace', 'SFMono-Regular', 'SF Mono', 'Menlo', 'Consolas',
          'Liberation Mono', 'monospace',
        ],
      },
      colors: {
        // Purple-tinted neutrals. ink-900 is proton's heading colour.
        ink: {
          50: '#f9f9fb',
          100: '#f1f0f6',
          200: '#e4e2ec',
          300: '#cbc8da',
          400: '#9d9ab1',
          500: '#6f6b8a',
          600: '#565271',
          700: '#40395f',
          800: '#2a2350',
          900: '#1b1340',
          950: '#08031f',
        },
        // proton.me purple scale.
        brand: {
          50: '#f7f5ff',
          100: '#eee9ff',
          200: '#e2dbff',
          300: '#c4b5ff',
          400: '#9a82ff',
          500: '#6d4aff',
          600: '#6439ed',
          700: '#5127ce',
          800: '#372580',
          900: '#1b1340',
          950: '#08031f',
        },
      },
      maxWidth: {
        // proton.me caps its outer band at 120rem with a 4rem gutter; 96rem
        // keeps the same 1312px column at 1440px while stopping card grids from
        // stretching past their ~1400px width on very wide monitors.
        content: '120rem',
        measure: '45.625rem',
      },
      borderRadius: {
        card: '1.5rem',
        panel: '1.75rem',
        hero: '2rem',
      },
      boxShadow: {
        card: '0 1px 2px rgba(27,19,64,.04), 0 16px 40px -20px rgba(27,19,64,.16)',
        lift: '0 2px 6px rgba(27,19,64,.06), 0 28px 60px -24px rgba(55,37,128,.32)',
        cta: '0 10px 30px -10px rgba(109,74,255,.55)',
        glow: '0 0 0 1px rgba(255,255,255,.08), 0 40px 80px -32px rgba(8,3,31,.7)',
      },
      keyframes: {
        'fade-up': {
          from: { opacity: '0', transform: 'translateY(14px)' },
          to: { opacity: '1', transform: 'translateY(0)' },
        },
        drift: {
          '0%,100%': { transform: 'translate3d(0,0,0) scale(1)' },
          '50%': { transform: 'translate3d(0,-24px,0) scale(1.08)' },
        },
      },
      animation: {
        'fade-up': 'fade-up .7s cubic-bezier(.22,.61,.36,1) both',
        drift: 'drift 18s ease-in-out infinite',
      },
    },
  },
  plugins: [],
}
