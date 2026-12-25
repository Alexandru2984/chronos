import '@testing-library/jest-dom';

// Polyfill ResizeObserver for Recharts and React Flow in jsdom tests
if (typeof globalThis.ResizeObserver === 'undefined') {
  globalThis.ResizeObserver = class ResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}
