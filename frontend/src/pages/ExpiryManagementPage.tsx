import { useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, RefreshCw, ShieldAlert } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { ExpiryOverview } from '@/types/api';
import { formatCurrency, formatNumber } from '@/lib/utils';
import { KpiCard, PageHeader, PermissionGate, StatusBadge } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

export function ExpiryManagementPage() {
  const navigate = useNavigate();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const { data, isLoading } = useQuery({
    queryKey: ['expiry-overview', selectedBranchId],
    queryFn: () =>
      apiRequest<ExpiryOverview>(
        selectedBranchId ? `/batches/expiry-overview?branch_id=${selectedBranchId}` : '/batches/expiry-overview',
      ),
  });

  const sweepMutation = useMutation({
    mutationFn: () => apiRequest<{ marked_expired: number }>('/batches/sweep-expired', { method: 'POST' }),
    onSuccess: (r) => {
      notify('success', 'Expiry sweep completed', `${r.marked_expired} expired batches formally flagged EXPIRED.`);
      void qc.invalidateQueries({ queryKey: ['expiry-overview'] });
      void qc.invalidateQueries({ queryKey: ['batches'] });
    },
    onError: (err) => notify('error', 'Sweep failed', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Expiry & Shelf-Life Control"
        description="Real-time FEFO alerts, branch expiry risk exposure, and automated backend allocation blocking."
        actions={
          <PermissionGate permission="batches:manage">
            <Button variant="outline" onClick={() => sweepMutation.mutate()} disabled={sweepMutation.isPending}>
              <RefreshCw className="h-4 w-4" /> Sweep &amp; Flag Expired Batches
            </Button>
          </PermissionGate>
        }
      />

      {isLoading || !data ? (
        <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => <div key={i} className="h-28 rounded-lg border bg-card animate-pulse" />)}
        </div>
      ) : (
        <>
          <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
            <KpiCard
              title="Expired Stock (Blocked)"
              value={data.expired_count}
              subtitle={`${formatNumber(data.expired_qty, 0)} units · ${formatCurrency(data.expired_value)}`}
              icon={AlertTriangle}
              tone={data.expired_count > 0 ? 'danger' : 'success'}
            />
            <KpiCard
              title="Expiring Within 30 Days"
              value={data.expiring_30_count}
              subtitle={`${formatNumber(data.expiring_30_qty, 0)} units · ${formatCurrency(data.expiring_30_value)}`}
              icon={AlertTriangle}
              tone={data.expiring_30_count > 0 ? 'warning' : 'default'}
              highlight
            />
            <KpiCard title="Expiring Within 90 Days" value={data.expiring_90_count} subtitle="Monitor rotation velocity" />
            <KpiCard title="Quarantined / Recalled" value={data.quarantined_count} icon={ShieldAlert} />
          </div>

          <Card>
            <CardHeader>
              <CardTitle>Branch-Wise Expiry Exposure</CardTitle>
              <CardDescription>Expired and near-term (30-day) at-risk stock valuation per branch</CardDescription>
            </CardHeader>
            <CardContent className="p-0 overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                    <th className="px-4 py-2.5 text-left">Branch</th>
                    <th className="px-4 py-2.5 text-right">Expired Batches</th>
                    <th className="px-4 py-2.5 text-right">Expiring ≤30d</th>
                    <th className="px-4 py-2.5 text-right">At-Risk Stock Value</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {data.branch_breakdown.map((b) => (
                    <tr key={b.branch_id}>
                      <td className="px-4 py-2.5 font-medium">{b.branch_name}</td>
                      <td className="px-4 py-2.5 text-right tabular-nums text-destructive font-semibold">{b.expired_count}</td>
                      <td className="px-4 py-2.5 text-right tabular-nums text-amber-700 dark:text-[#D39B63] font-semibold">{b.expiring_30_count}</td>
                      <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(b.at_risk_value)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Near-Expiry Batches (FEFO Priority Queue)</CardTitle>
              <CardDescription>Active batches expiring within the next 60 days — click a batch to inspect or quarantine</CardDescription>
            </CardHeader>
            <CardContent className="p-0 overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                    <th className="px-4 py-2.5 text-left">Batch #</th>
                    <th className="px-4 py-2.5 text-left">Product</th>
                    <th className="px-4 py-2.5 text-left">Branch / Warehouse</th>
                    <th className="px-4 py-2.5 text-left">Expiry Date</th>
                    <th className="px-4 py-2.5 text-right">Available</th>
                    <th className="px-4 py-2.5 text-left">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {data.urgent_batches.map((b) => (
                    <tr key={b.id} onClick={() => navigate(`/inventory/batches/${b.id}`)} className="cursor-pointer hover:bg-secondary/35">
                      <td className="px-4 py-2.5 font-mono text-xs font-medium">{b.batch_number}</td>
                      <td className="px-4 py-2.5"><p className="font-medium">{b.product_name}</p><p className="text-xs font-mono text-muted-foreground">{b.product_sku}</p></td>
                      <td className="px-4 py-2.5 text-xs">{b.branch_name} · {b.warehouse_name}</td>
                      <td className="px-4 py-2.5 font-mono text-xs">{b.expiry_date} ({b.days_to_expiry}d)</td>
                      <td className="px-4 py-2.5 text-right tabular-nums font-semibold">{formatNumber(b.available_qty, 0)}</td>
                      <td className="px-4 py-2.5"><StatusBadge status={b.status} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
