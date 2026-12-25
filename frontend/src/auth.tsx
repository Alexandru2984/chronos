import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { api, ApiError, setCsrfToken, UNAUTHENTICATED_EVENT } from './api/client';
import type { Session, User } from './api/types';

interface Auth {
  user: User | null;
  /** True until the first session check finishes. */
  loading: boolean;
  error: Error | undefined;
  login: (email: string, password: string) => Promise<void>;
  register: (email: string, password: string, displayName: string) => Promise<void>;
  logout: () => Promise<void>;
  setUser: (user: User) => void;
}

const AuthContext = createContext<Auth | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<Error>();

  const accept = useCallback((session: Session) => {
    setCsrfToken(session.csrfToken);
    setUser(session.user);
  }, []);
  const clear = useCallback(() => {
    setCsrfToken('');
    setUser(null);
  }, []);

  useEffect(() => {
    api
      .get<Session>('/auth/me')
      .then(accept)
      .catch((failure: unknown) => {
        if (!(failure instanceof ApiError && failure.status === 401)) setError(failure as Error);
      })
      .finally(() => setLoading(false));
    window.addEventListener(UNAUTHENTICATED_EVENT, clear);
    return () => window.removeEventListener(UNAUTHENTICATED_EVENT, clear);
  }, [accept, clear]);

  const value = useMemo<Auth>(
    () => ({
      user,
      loading,
      error,
      setUser,
      login: async (email, password) => accept(await api.post<Session>('/auth/login', { email, password })),
      register: async (email, password, displayName) =>
        accept(await api.post<Session>('/auth/register', { email, password, displayName })),
      logout: async () => {
        await api.post('/auth/logout');
        clear();
      },
    }),
    [user, loading, error, accept, clear],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error('useAuth requires AuthProvider');
  return auth;
}
