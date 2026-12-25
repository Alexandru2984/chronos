import '@testing-library/jest-dom/vitest';
import { vi } from 'vitest';

class MockEventSource {
  static CLOSED = 2;
  static instances: MockEventSource[] = [];
  readyState = 0;
  listeners: Record<string, Array<(ev: MessageEvent) => void>> = {};
  constructor(public url: string, public options?: EventSourceInit) {
    MockEventSource.instances.push(this);
  }
  addEventListener(type: string, fn: (ev: MessageEvent) => void) {
    (this.listeners[type] ??= []).push(fn);
  }
  close() { this.readyState = MockEventSource.CLOSED; }
  emit(type: string, data: unknown) {
    for (const fn of this.listeners[type] ?? []) {
      fn({ data: JSON.stringify(data) } as MessageEvent);
    }
  }
}

vi.stubGlobal('EventSource', MockEventSource);
vi.stubGlobal('ResizeObserver', class {
  observe() {}
  unobserve() {}
  disconnect() {}
});

export { MockEventSource };
