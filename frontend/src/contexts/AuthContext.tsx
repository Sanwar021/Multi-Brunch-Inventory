import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { apiRequest, clearSessionTokens, getAccessToken, getRefreshToken, setSessionTokens } from '@/lib/api';
import type { AuthTokensResponse, User } from '@/types/api';

interface AuthContextValue {
  user: User | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshProfile: () => Promise<void>;
  hasPermission: (code: string) => boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);

  const refreshProfile = useCallback(async () => {
    const tok = getAccessToken();
    if (!tok) {
      setUser(null);
      setLoading(false);
      return;
    }
    try {
      const me = await apiRequest<User>('/auth/me');
      setUser(me);
    } catch {
      clearSessionTokens();
      setUser(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshProfile();
  }, [refreshProfile]);

  const login = useCallback(async (email: string, password: string) => {
    const res = await apiRequest<AuthTokensResponse>('/auth/login', {
      method: 'POST',
      body: { email, password },
    });
    setSessionTokens(res.access_token, res.refresh_token);
    setUser(res.user);
  }, []);

  const logout = useCallback(async () => {
    try {
      const rt = getRefreshToken();
      await apiRequest('/auth/logout', { method: 'POST', body: { refresh_token: rt || '' } });
    } catch {
      // ignore logout error
    } finally {
      clearSessionTokens();
      setUser(null);
    }
  }, []);

  const hasPermission = useCallback(
    (code: string) => {
      if (!user?.permissions) return false;
      return user.permissions.includes(code);
    },
    [user],
  );

  return (
    <AuthContext.Provider value={{ user, loading, login, logout, refreshProfile, hasPermission }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}
