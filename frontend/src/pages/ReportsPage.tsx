import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { CheckCircle2, Download, FileDown, RefreshCw, ShieldAlert } from 'lucide-react';
import { apiRequest, downloadFile } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { ReconciliationReport, ReportTable } from '@/types/api';
import { formatDateTime } from '@/lib/utils';
import { KpiCard, PageHeader, PermissionGate } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input, Label, SelectField } from '@/components/ui/input';

const REPORT_OPTIONS: Record<string, { label: string; types: { value: string; label: string }[] }> = {
  inventory: {
    label: 'Inventory Reports',
    types: [
      { value: 'current_stock', label: 'Current Stock Report' },
      { value: 'branch_stock', label: 'Branch-Wise Stock Report' },
      { value: 'warehouse_stock', label: 'Warehouse-Wise Stock Report' },
      { value: 'stock_ledger', label: 'Stock Ledger Report' },
      { value: 'product_movement', label: 'Product Movement Report' },
      { value: 'stock_adjustments', label: 'Stock Adjustment Report' },
    ],
  },
  procurement: {
    label: 'Procurement Reports',
    types: [
      { value: 'purchase_orders', label: 'Purchase Order Report' },
      { value: 'grns', label: 'Goods Received Notes Report' },
      { value: 'supplier_performance', label: 'Supplier Performance Report' },
      { value: 'reorder_recommendations', label: 'Reorder Recommendation Report' },
    ],
  },
  transfers: {
    label: 'Transfer Reports',
    types: [{ value: 'transfers', label: 'Multi-Branch Transfer Report' }],
  },
  expiry: {
    label: 'Expiry & Batch Reports',
    types: [
      { value: 'expiry', label: 'Expiry Exposure Report' },
      { value: 'batch_stock', label: 'Batch-Wise Stock Report' },
    ],
  },
  valuation: {
    label: 'Valuation Reports',
    types: [{ value: 'inventory_valuation', label: 'Inventory Valuation Report' }],
  },
};

export function ReportsPage({ section }: { section: keyof typeof REPORT_OPTIONS }) {
  const { selectedBranchId } = useApp();
  const group = REPORT_OPTIONS[section] || REPORT_OPTIONS.inventory;
  const [reportType, setReportType] = useState(group.types[0].value);
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');

  const effectiveType = group.types.some((t) => t.value === reportType) ? reportType : group.types[0].value;

  const buildQueryString = (format?: string) => {
    const qs = new URLSearchParams({ type: effectiveType });
    if (selectedBranchId) qs.set('branch_id', selectedBranchId);
    if (dateFrom) qs.set('date_from', dateFrom);
    if (dateTo) qs.set('date_to', dateTo);
    if (format) qs.set('format', format);
    return qs.toString();
  };

  const { data, isLoading, refetch } = useQuery({
    queryKey: ['report', effectiveType, selectedBranchId, dateFrom, dateTo],
    queryFn: () => apiRequest<ReportTable>(`/reports?${buildQueryString()}`),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title={group.label}
        description="Permission-scoped, branch-isolated operational and financial exports."
        actions={
          <PermissionGate permission="reports:export">
            <Button variant="outline" onClick={() => void downloadFile(`/reports?${buildQueryString('csv')}`, `${effectiveType}.csv`)}>
              <Download className="h-4 w-4" /> Export CSV
            </Button>
            <Button onClick={() => void downloadFile(`/reports?${buildQueryString('pdf')}`, `${effectiveType}.pdf`)}>
              <FileDown className="h-4 w-4" /> Export PDF
            </Button>
          </PermissionGate>
        }
      />

      <Card className="p-4 flex flex-col sm:flex-row sm:flex-wrap sm:items-end gap-3">
        <div className="space-y-1 w-full sm:w-64">
          <Label>Report View</Label>
          <SelectField value={effectiveType} onChange={(e) => setReportType(e.target.value)}>
            {group.types.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
          </SelectField>
        </div>
        <div className="space-y-1 w-full sm:w-40">
          <Label>From Date</Label>
          <Input type="date" value={dateFrom} onChange={(e) => setDateFrom(e.target.value)} />
        </div>
        <div className="space-y-1 w-full sm:w-40">
          <Label>To Date</Label>
          <Input type="date" value={dateTo} onChange={(e) => setDateTo(e.target.value)} />
        </div>
        <Button variant="outline" onClick={() => void refetch()} className="w-full sm:w-auto">
          <RefreshCw className="h-4 w-4" /> Refresh
        </Button>
      </Card>

      {data?.summary && Object.keys(data.summary).length > 0 && (
        <div className="flex flex-wrap gap-3">
          {Object.entries(data.summary).map(([k, v]) => (
            <Card key={k} className="px-4 py-2.5 text-xs">
              <span className="uppercase text-muted-foreground mr-2">{k.replace(/_/g, ' ')}:</span>
              <strong className="font-mono text-sm">{v}</strong>
            </Card>
          ))}
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-sm">{data?.title || group.label}</CardTitle>
          {data?.generated_at && <CardDescription>Generated {formatDateTime(data.generated_at)} · {data.rows.length} rows</CardDescription>}
        </CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          {isLoading ? (
            <div className="p-6 h-48 animate-pulse bg-muted/30" />
          ) : (
            <table className="w-full text-xs sm:text-sm">
              <thead>
                <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                  {(data?.headers || []).map((h) => (
                    <th key={h} className="px-4 py-2.5 text-left whitespace-nowrap">{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y">
                {(data?.rows || []).map((row, idx) => (
                  <tr key={idx} className="hover:bg-secondary/30">
                    {row.map((cell, ci) => (
                      <td key={ci} className="px-4 py-2 whitespace-nowrap tabular-nums">{cell}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

export function ReconciliationPage() {
  const { selectedBranchId } = useApp();

  const { data, isLoading, refetch, isFetching } = useQuery({
    queryKey: ['reconciliation', selectedBranchId],
    queryFn: () =>
      apiRequest<ReconciliationReport>(
        selectedBranchId ? `/inventory/reconciliation?branch_id=${selectedBranchId}` : '/inventory/reconciliation',
      ),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Ledger vs. Balance Reconciliation"
        description="Cryptographic-precision verification comparing materialized inventory_balances across all 6 buckets against the immutable stock_ledger."
        actions={
          <Button onClick={() => void refetch()} disabled={isFetching}>
            <RefreshCw className={`h-4 w-4 ${isFetching ? 'animate-spin' : ''}`} /> Run Reconciliation Check
          </Button>
        }
      />

      {isLoading || !data ? (
        <div className="h-36 rounded-lg border bg-card animate-pulse" />
      ) : (
        <>
          <div className="grid gap-4 grid-cols-1 md:grid-cols-3">
            <KpiCard
              title="Integrity Status"
              value={data.consistent ? '100% CONSISTENT' : 'DISCREPANCY DETECTED'}
              subtitle={`Checked ${formatDateTime(data.checked_at)}`}
              icon={data.consistent ? CheckCircle2 : ShieldAlert}
              tone={data.consistent ? 'success' : 'danger'}
              highlight
            />
            <KpiCard title="Balance Tuples Verified" value={data.checked_rows} subtitle="Across ON_HAND, RESERVED, INCOMING, IN_TRANSIT, QUARANTINED, DAMAGED" />
            <KpiCard title="Discrepancies Found" value={data.discrepancy_count} tone={data.discrepancy_count === 0 ? 'success' : 'danger'} />
          </div>

          {data.consistent ? (
            <Card className="p-8 text-center">
              <CheckCircle2 className="h-10 w-10 text-emerald-600 dark:text-[#91A58D] mx-auto mb-2" />
              <p className="font-semibold">Zero Balance Drift</p>
              <p className="text-sm text-muted-foreground mt-1">
                Every materialized inventory balance matches the sum of immutable stock_ledger mutations to 4 decimal places.
              </p>
            </Card>
          ) : (
            <Card>
              <CardHeader><CardTitle className="text-sm text-destructive">Discrepancies</CardTitle></CardHeader>
              <CardContent className="p-0 overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                      <th className="px-4 py-2 text-left">Branch / Warehouse</th>
                      <th className="px-4 py-2 text-left">SKU</th>
                      <th className="px-4 py-2 text-left">Bucket</th>
                      <th className="px-4 py-2 text-right">Balance</th>
                      <th className="px-4 py-2 text-right">Ledger Sum</th>
                      <th className="px-4 py-2 text-right">Diff</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {data.discrepancies.map((d, i) => (
                      <tr key={i}>
                        <td className="px-4 py-2">{d.branch_name} / {d.warehouse_name}</td>
                        <td className="px-4 py-2 font-mono text-xs">{d.product_sku}</td>
                        <td className="px-4 py-2">{d.bucket}</td>
                        <td className="px-4 py-2 text-right font-mono">{d.balance_qty}</td>
                        <td className="px-4 py-2 text-right font-mono">{d.ledger_sum_qty}</td>
                        <td className="px-4 py-2 text-right font-mono text-destructive">{d.discrepancy_qty}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </CardContent>
            </Card>
          )}
        </>
      )}
    </div>
  );
}
