import React, { useState } from 'react';
import { AlertTriangle, Check, ChevronLeft, ChevronRight, Copy, Inbox, Loader2, RefreshCw, Search } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { useAuth } from '@/contexts/AuthContext';
import { cn } from '@/lib/utils';

export function StatusBadge({ status }: { status: string }) {
  const s = (status || '').toUpperCase();
  const variantMap: Record<string, 'default' | 'secondary' | 'gold' | 'success' | 'warning' | 'danger' | 'outline'> = {
    ACTIVE: 'success',
    APPROVED: 'default',
    POSTED: 'success',
    FULLY_RECEIVED: 'success',
    RECEIVED: 'success',
    FULFILLED: 'success',
    CLOSED: 'secondary',
    SUBMITTED: 'gold',
    PARTIALLY_RECEIVED: 'gold',
    DISPATCHED: 'default',
    COUNTING: 'gold',
    OPEN: 'default',
    DRAFT: 'outline',
    REORDER: 'warning',
    URGENT: 'danger',
    QUARANTINED: 'warning',
    EXPIRED: 'danger',
    RECALLED: 'danger',
    REJECTED: 'danger',
    CANCELLED: 'outline',
    BLOCKED: 'danger',
    INACTIVE: 'outline',
    EXCESS: 'secondary',
    DEPLETED: 'outline',
  };
  return <Badge variant={variantMap[s] || 'secondary'}>{s.replace(/_/g, ' ')}</Badge>;
}

export function KpiCard({
  title,
  value,
  subtitle,
  icon: Icon,
  highlight = false,
  tone = 'default',
}: {
  title: string;
  value: string | number;
  subtitle?: string;
  icon?: React.ComponentType<{ className?: string }>;
  highlight?: boolean;
  tone?: 'default' | 'warning' | 'danger' | 'success';
}) {
  return (
    <Card className={cn('p-4 relative overflow-hidden transition-shadow hover:shadow-elevated dark:bg-[#1E1E1E] dark:border-[#34312E]', highlight && 'border-gold/50 dark:border-[#63402D]')}>
      {highlight && <div className="absolute top-0 left-0 right-0 h-0.5 bg-gold dark:bg-[#D47A45]" />}
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <p className="text-xs font-medium uppercase tracking-wider leading-snug text-muted-foreground dark:text-[#AAA39B]">{title}</p>
          <p
            className={cn(
              'mt-1.5 text-[clamp(1.125rem,0.98rem+0.6vw,1.5rem)] font-semibold tracking-tight tabular-nums break-words dark:text-[#F1EEE9]',
              tone === 'danger' && 'text-destructive dark:text-[#C77C70]',
              tone === 'warning' && 'text-amber-700 dark:text-[#D39B63]',
              tone === 'success' && 'text-emerald-700 dark:text-[#91A58D]',
            )}
          >
            {value}
          </p>
          {subtitle && <p className="mt-1 text-xs text-muted-foreground break-words dark:text-[#938C84]">{subtitle}</p>}
        </div>
        {Icon && (
          <div className="shrink-0 rounded-md border bg-secondary/70 p-2 text-primary dark:bg-[#222120] dark:border-[#34312E] dark:text-[#E39160]">
            <Icon className="h-4 w-4" />
          </div>
        )}
      </div>
    </Card>
  );
}

export function CopyableCode({ value, className }: { value: string; className?: string }) {
  const [copied, setCopied] = useState(false);
  const copy = (e: React.MouseEvent) => {
    e.stopPropagation();
    void navigator.clipboard.writeText(value);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };
  return (
    <button
      type="button"
      onClick={copy}
      title="Copy reference"
      aria-label={`Copy ${value}`}
      className={cn(
        'inline-flex items-center gap-1.5 font-mono text-xs font-medium text-foreground/90 hover:text-primary transition-colors min-h-[32px] sm:min-h-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-sm',
        className,
      )}
    >
      <span>{value}</span>
      {copied ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3 text-muted-foreground/70" />}
    </button>
  );
}

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string;
  description?: string;
  actions?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between pb-4 sm:pb-5 border-b">
      <div className="min-w-0 flex-1">
        <h1 className="text-[clamp(1.25rem,1.05rem+0.85vw,1.5rem)] font-semibold tracking-tight leading-snug break-words">{title}</h1>
        {description && <p className="text-sm text-muted-foreground mt-0.5 leading-relaxed">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2 no-print w-full sm:w-auto sm:justify-end">{actions}</div>}
    </div>
  );
}

export interface ColumnDef<T> {
  key: string;
  header: string;
  align?: 'left' | 'right';
  className?: string;
  render: (row: T) => React.ReactNode;
}

export function DataTable<T>({
  columns,
  data,
  loading,
  error,
  onRetry,
  emptyTitle = 'No records found',
  emptyDescription = 'Adjust your filters or create a new record to get started.',
  search,
  onSearchChange,
  searchPlaceholder = 'Search...',
  filters,
  page,
  totalPages,
  total,
  onPageChange,
  onRowClick,
  rowKey,
}: {
  columns: ColumnDef<T>[];
  data: T[];
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  search?: string;
  onSearchChange?: (val: string) => void;
  searchPlaceholder?: string;
  filters?: React.ReactNode;
  page?: number;
  totalPages?: number;
  total?: number;
  onPageChange?: (nextPage: number) => void;
  onRowClick?: (row: T) => void;
  rowKey: (row: T) => string;
}) {
  return (
    <Card className="overflow-hidden min-w-0 dark:bg-[#1E1E1E] dark:border-[#34312E]">
      {(onSearchChange || filters) && (
        <div className="flex flex-col gap-3 border-b bg-secondary/30 p-3 sm:p-4 sm:flex-row sm:items-center sm:justify-between dark:bg-[#222120] dark:border-[#292725]">
          {onSearchChange && (
            <div className="relative w-full sm:max-w-xs min-w-0">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground dark:text-[#AAA39B] pointer-events-none" />
              <Input
                value={search ?? ''}
                onChange={(e) => onSearchChange(e.target.value)}
                placeholder={searchPlaceholder}
                className="pl-9 bg-card dark:bg-[#191919]"
              />
            </div>
          )}
          {filters && (
            <div className="flex flex-col sm:flex-row sm:flex-wrap items-stretch sm:items-center gap-2 w-full sm:w-auto">
              {filters}
            </div>
          )}
        </div>
      )}

      {error ? (
        <div className="flex flex-col items-center justify-center py-12 px-4 text-center">
          <AlertTriangle className="h-8 w-8 text-destructive mb-2" />
          <p className="font-medium text-sm">Failed to load records</p>
          <p className="text-xs text-muted-foreground mt-1 max-w-md">
            {error instanceof Error ? error.message : 'An error occurred while querying the API.'}
          </p>
          {onRetry && (
            <Button variant="outline" size="sm" className="mt-4" onClick={onRetry}>
              <RefreshCw className="h-3.5 w-3.5" /> Retry
            </Button>
          )}
        </div>
      ) : loading ? (
        <div className="p-4 sm:p-6 space-y-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="h-9 w-full rounded bg-muted animate-pulse" />
          ))}
        </div>
      ) : data.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-14 px-4 text-center">
          <Inbox className="h-9 w-9 text-muted-foreground/60 mb-2" />
          <p className="font-medium text-sm">{emptyTitle}</p>
          <p className="text-xs text-muted-foreground mt-1 max-w-sm">{emptyDescription}</p>
        </div>
      ) : (
        <div className="w-full overflow-x-auto" role="region" aria-label="Scrollable table">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b bg-secondary/40 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {columns.map((c) => (
                  <th
                    key={c.key}
                    className={cn('px-3 sm:px-4 py-3 whitespace-nowrap', c.align === 'right' ? 'text-right' : 'text-left', c.className)}
                  >
                    {c.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y">
              {data.map((row) => (
                <tr
                  key={rowKey(row)}
                  onClick={onRowClick ? () => onRowClick(row) : undefined}
                  className={cn(
                    'transition-colors hover:bg-secondary/35',
                    onRowClick && 'cursor-pointer',
                  )}
                >
                  {columns.map((c) => (
                    <td
                      key={c.key}
                      className={cn('px-3 sm:px-4 py-3 align-middle', c.align === 'right' ? 'text-right tabular-nums' : 'text-left', c.className)}
                    >
                      {c.render(row)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {page !== undefined && totalPages !== undefined && totalPages > 1 && onPageChange && (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between border-t bg-secondary/20 px-4 py-3 text-xs text-muted-foreground dark:bg-[#222120] dark:border-[#302D29] dark:text-[#AAA39B]">
          <span>
            Page <strong className="text-foreground">{page}</strong> of <strong className="text-foreground">{totalPages}</strong>
            {total !== undefined && ` · ${total} total records`}
          </span>
          <div className="flex items-center gap-1.5">
            <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => onPageChange(page - 1)} className="flex-1 sm:flex-none">
              <ChevronLeft className="h-3.5 w-3.5" /> Prev
            </Button>
            <Button variant="outline" size="sm" disabled={page >= totalPages} onClick={() => onPageChange(page + 1)} className="flex-1 sm:flex-none">
              Next <ChevronRight className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}

export function ConfirmActionDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = 'Confirm',
  destructive = false,
  loading = false,
  requireReason = false,
  reasonLabel = 'Reason',
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  confirmLabel?: string;
  destructive?: boolean;
  loading?: boolean;
  requireReason?: boolean;
  reasonLabel?: string;
  onConfirm: (reason: string) => void;
}) {
  const [reason, setReason] = useState('');
  const handleConfirm = () => {
    if (requireReason && !reason.trim()) return;
    onConfirm(reason.trim());
    setReason('');
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {requireReason && (
          <div className="space-y-1.5">
            <label className="text-xs font-medium">{reasonLabel} *</label>
            <Input
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder={`Enter ${reasonLabel.toLowerCase()}...`}
            />
          </div>
        )}
        <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={loading}>
            Cancel
          </Button>
          <Button
            variant={destructive ? 'destructive' : 'default'}
            disabled={loading || (requireReason && !reason.trim())}
            onClick={handleConfirm}
          >
            {loading && <Loader2 className="h-4 w-4 animate-spin" />}
            {confirmLabel}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function PermissionGate({ permission, children }: { permission: string; children: React.ReactNode }) {
  const { hasPermission } = useAuth();
  if (!hasPermission(permission)) return null;
  return <>{children}</>;
}
