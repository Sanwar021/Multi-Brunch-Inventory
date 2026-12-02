import type { AuthTokensResponse } from '@/types/api';

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

const ACCESS_KEY = 'atlas_access_token';
const REFRESH_KEY = 'atlas_refresh_token';

export function getAccessToken(): string | null {
  return localStorage.getItem(ACCESS_KEY);
}

export function getRefreshToken(): string | null {
  return localStorage.getItem(REFRESH_KEY);
}

export function setSessionTokens(access: string, refresh: string) {
  localStorage.setItem(ACCESS_KEY, access);
  localStorage.setItem(REFRESH_KEY, refresh);
}

export function clearSessionTokens() {
  localStorage.removeItem(ACCESS_KEY);
  localStorage.removeItem(REFRESH_KEY);
}

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, string>;

  constructor(status: number, code: string, message: string, details?: Record<string, string>) {
    super(message);
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

let refreshPromise: Promise<string | null> | null = null;

async function refreshAccessToken(): Promise<string | null> {
  if (refreshPromise) return refreshPromise;
  const rt = getRefreshToken();
  if (!rt) return null;

  refreshPromise = (async () => {
    try {
      const res = await fetch(`${API_BASE}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: rt }),
      });
      if (!res.ok) {
        clearSessionTokens();
        return null;
      }
      const json = (await res.json()) as { data: AuthTokensResponse };
      setSessionTokens(json.data.access_token, json.data.refresh_token);
      return json.data.access_token;
    } catch {
      clearSessionTokens();
      return null;
    } finally {
      refreshPromise = null;
    }
  })();

  return refreshPromise;
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  idempotencyKey?: string;
  isFormData?: boolean;
}

export async function apiRequest<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const token = getAccessToken();
  const headers: Record<string, string> = {};
  if (!opts.isFormData) {
    headers['Content-Type'] = 'application/json';
  }
  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }
  if (opts.idempotencyKey) {
    headers['Idempotency-Key'] = opts.idempotencyKey;
  }

  const doFetch = (authTok: string | null) => {
    const h = { ...headers };
    if (authTok) h['Authorization'] = `Bearer ${authTok}`;
    return fetch(`${API_BASE}${path}`, {
      method: opts.method || 'GET',
      headers: h,
      body: opts.isFormData
        ? (opts.body as BodyInit)
        : opts.body !== undefined
          ? JSON.stringify(opts.body)
          : undefined,
    });
  };

  let res = await doFetch(token);
  if (res.status === 401 && path !== '/auth/login' && path !== '/auth/refresh') {
    const newTok = await refreshAccessToken();
    if (newTok) {
      res = await doFetch(newTok);
    }
  }

  const text = await res.text();
  let parsed: { data?: T; error?: { code: string; message: string; details?: Record<string, string> } } = {};
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      // non-json error
    }
  }

  if (!res.ok) {
    const errObj = parsed.error;
    throw new ApiError(
      res.status,
      errObj?.code || 'HTTP_ERROR',
      errObj?.message || `Request failed with status ${res.status}`,
      errObj?.details,
    );
  }

  return parsed.data as T;
}

export async function downloadFile(path: string, filename: string) {
  const token = getAccessToken();
  const res = await fetch(`${API_BASE}${path}`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });
  if (!res.ok) {
    throw new ApiError(res.status, 'DOWNLOAD_ERROR', 'Failed to download file');
  }
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
