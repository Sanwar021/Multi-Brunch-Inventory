import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

let activeBaseCurrency = 'BDT';

export function setDefaultCurrency(currency: string) {
  if (currency && currency.trim().length === 3) {
    activeBaseCurrency = currency.trim().toUpperCase();
  }
}

export function getCurrencySymbol(currency?: string): string {
  const code = (currency || activeBaseCurrency).toUpperCase();
  if (code === 'BDT') return '৳';
  if (code === 'EUR') return '€';
  if (code === 'GBP') return '£';
  return '$';
}

export function formatCurrency(value: string | number | undefined | null, currency?: string): string {
  const num = Number(value ?? 0);
  const code = (currency || activeBaseCurrency).toUpperCase();
  if (Number.isNaN(num)) return `${getCurrencySymbol(code)}0.00`;
  if (code === 'BDT') {
    return `৳${new Intl.NumberFormat('en-US', {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(num)}`;
  }
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: code,
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(num);
}

export function formatNumber(value: string | number | undefined | null, decimals = 2): string {
  const num = Number(value ?? 0);
  if (Number.isNaN(num)) return '0';
  return new Intl.NumberFormat('en-US', {
    minimumFractionDigits: num % 1 === 0 ? 0 : decimals,
    maximumFractionDigits: decimals,
  }).format(num);
}

export function formatDate(value?: string | null): string {
  if (!value) return '—';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleDateString('en-US', { year: 'numeric', month: 'short', day: 'numeric' });
}

export function formatDateTime(value?: string | null): string {
  if (!value) return '—';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString('en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function generateIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2, 11)}`;
}

export function extractErrorMessage(err: unknown): string {
  if (!err) return 'An unexpected error occurred.';
  if (typeof err === 'string') return err;
  if (err instanceof Error) return err.message;
  return 'Request failed.';
}
