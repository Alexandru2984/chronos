import { useCallback, useEffect, useState } from 'react';

export type ThemePreference = 'light' | 'dark' | 'system';

const KEY = 'chronos.theme';
const EVENT = 'chronos:theme';

function read(): ThemePreference {
  try {
    const saved = window.localStorage.getItem(KEY);
    return saved === 'light' || saved === 'dark' ? saved : 'system';
  } catch {
    return 'system';
  }
}

const systemDark = () => window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false;

export function useTheme() {
  const [preference, setPreference] = useState<ThemePreference>(read);
  const [system, setSystem] = useState(systemDark);
  const dark = preference === 'dark' || (preference === 'system' && system);

  useEffect(() => {
    const media = window.matchMedia?.('(prefers-color-scheme: dark)');
    const onSystem = () => setSystem(systemDark());
    const onPreference = () => setPreference(read());
    media?.addEventListener('change', onSystem);
    window.addEventListener(EVENT, onPreference);
    return () => {
      media?.removeEventListener('change', onSystem);
      window.removeEventListener(EVENT, onPreference);
    };
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
  }, [dark]);

  const set = useCallback((next: ThemePreference) => {
    try {
      if (next === 'system') window.localStorage.removeItem(KEY);
      else window.localStorage.setItem(KEY, next);
    } catch {
      // Storage may be disabled; the choice then lasts for this page only.
    }
    setPreference(next);
    window.dispatchEvent(new Event(EVENT));
  }, []);

  return { preference, dark, set };
}
