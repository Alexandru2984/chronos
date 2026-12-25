import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api } from '../api/client';
import type { User } from '../types/chronos';

interface AuthContextValue {
  user: User | null;
  loading: boolean;
  maxJobTicks: number;
  login: (identifier: string, password: string) => Promise<void>;
  register: (email: string, username: string, displayName: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [maxJobTicks, setMaxJobTicks] = useState(1000);

  const refresh = useCallback(async () => {
    try {
      const res = await api.me();
      setUser(res.user);
      if (res.max_job_ticks) setMaxJobTicks(res.max_job_ticks);
    } catch {
      setUser(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const login = async (identifier: string, password: string) => {
    const res = await api.login({ identifier, password });
    setUser(res.user);
  };

  const register = async (email: string, username: string, displayName: string, password: string) => {
    const res = await api.register({ email, username, display_name: displayName, password });
    setUser(res.user);
  };

  const logout = async () => {
    await api.logout();
    setUser(null);
  };

  return (
    <AuthContext.Provider value={{ user, loading, maxJobTicks, login, register, logout, refresh }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}
