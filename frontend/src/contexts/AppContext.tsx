import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { CheckCircle2, AlertTriangle, X } from 'lucide-react';
import { setDefaultCurrency } from '@/lib/utils';

export interface ToastItem {
  id: string;
  type: 'success' | 'error';
  title: string;
  message?: string;
}

interface AppContextValue {
  darkMode: boolean;
  toggleDarkMode: () => void;
  selectedBranchId: string;
  setSelectedBranchId: (id: string) => void;
  currency: string;
  setCurrency: (c: string) => void;
  notify: (type: 'success' | 'error', title: string, message?: string) => void;
}

const AppContext = createContext<AppContextValue | null>(null);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [darkMode, setDarkMode] = useState<boolean>(() => localStorage.getItem('atlas_theme') === 'dark');
  const [selectedBranchId, setSelectedBranchId] = useState<string>('');
  const [currency, setCurrencyState] = useState<string>('BDT');
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const setCurrency = useCallback((c: string) => {
    const norm = (c || 'BDT').toUpperCase();
    setDefaultCurrency(norm);
    setCurrencyState(norm);
  }, []);

  useEffect(() => {
    const root = document.documentElement;
    if (darkMode) {
      root.classList.add('dark');
      localStorage.setItem('atlas_theme', 'dark');
    } else {
      root.classList.remove('dark');
      localStorage.setItem('atlas_theme', 'light');
    }
  }, [darkMode]);

  const toggleDarkMode = useCallback(() => setDarkMode((prev) => !prev), []);

  const notify = useCallback((type: 'success' | 'error', title: string, message?: string) => {
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setToasts((prev) => [...prev, { id, type, title, message }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 5000);
  }, []);

  return (
    <AppContext.Provider value={{ darkMode, toggleDarkMode, selectedBranchId, setSelectedBranchId, currency, setCurrency, notify }}>
      {children}
      <div className="fixed bottom-3 left-3 right-3 sm:left-auto sm:bottom-4 sm:right-4 z-50 flex flex-col gap-2 sm:w-full sm:max-w-md no-print">
        {toasts.map((t) => (
          <div
            key={t.id}
            className="flex items-start gap-3 rounded-lg border bg-card px-4 py-3 text-card-foreground shadow-elevated animate-in fade-in slide-in-from-bottom-2 dark:bg-[#252321] dark:border-[#34312E] dark:text-[#E5E0DA]"
          >
            {t.type === 'success' ? (
              <CheckCircle2 className="h-5 w-5 text-emerald-600 dark:text-[#91A58D] shrink-0 mt-0.5" />
            ) : (
              <AlertTriangle className="h-5 w-5 text-destructive dark:text-[#C77C70] shrink-0 mt-0.5" />
            )}
            <div className="flex-1 min-w-0 text-sm">
              <p className="font-semibold break-words">{t.title}</p>
              {t.message && <p className="text-muted-foreground mt-0.5 break-words">{t.message}</p>}
            </div>
            <button
              type="button"
              aria-label="Dismiss notification"
              onClick={() => setToasts((prev) => prev.filter((x) => x.id !== t.id))}
              className="flex h-9 w-9 shrink-0 -mr-1.5 -mt-1 items-center justify-center rounded-md text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        ))}
      </div>
    </AppContext.Provider>
  );
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}
