import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Info, RefreshCw, ShoppingCart, Sparkles } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { PageResult, ReorderSuggestion } from '@/types/api';
import { formatCurrency, formatNumber } from '@/lib/utils';
import { CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { SelectField } from '@/components/ui/input';

export function ReordersPage() {
  const navigate = useNavigate();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [urgency, setUrgency] = useState('');
  const [search, setSearch] = useState('');
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [explainItem, setExplainItem] = useState<ReorderSuggestion | null>(null);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['reorder-suggestions', selectedBranchId, urgency, search],
    queryFn: () => {
      const qs = new URLSearchParams({ status: 'OPEN', page_size: '100' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (urgency) qs.set('urgency', urgency);
      if (search) qs.set('search', search);
      return apiRequest<PageResult<ReorderSuggestion>>(`/reorder-suggestions?${qs.toString()}`);
    },
  });

  const generateMutation = useMutation({
    mutationFn: () =>
      apiRequest<ReorderSuggestion[]>(
        selectedBranchId ? `/reorder-suggestions/generate?branch_id=${selectedBranchId}` : '/reorder-suggestions/generate',
        { method: 'POST' },
      ),
    onSuccess: (list) => {
      notify('success', 'Reorder intelligence refreshed', `Evaluated and generated ${list.length} active recommendations.`);
      setSelectedIds([]);
      void qc.invalidateQueries({ queryKey: ['reorder-suggestions'] });
    },
    onError: (err) => notify('error', 'Generation failed', err instanceof Error ? err.message : 'Error'),
  });

  const convertMutation = useMutation({
    mutationFn: () =>
      apiRequest<{ id: string; po_number: string }[]>('/reorder-suggestions/convert-to-po', {
        method: 'POST',
        body: { suggestion_ids: selectedIds },
      }),
    onSuccess: (pos) => {
      notify('success', `Created ${pos.length} Draft Purchase Order(s)`, 'Review and submit draft POs for approval.');
      setSelectedIds([]);
      void qc.invalidateQueries({ queryKey: ['reorder-suggestions'] });
      if (pos.length === 1) navigate(`/procurement/purchase-orders/${pos[0].id}`);
      else navigate('/procurement/purchase-orders');
    },
    onError: (err) => notify('error', 'Conversion failed', err instanceof Error ? err.message : 'Error'),
  });

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const columns: ColumnDef<ReorderSuggestion>[] = [
    {
      key: 'sel',
      header: '',
      render: (r) =>
        Number(r.suggested_qty) > 0 && (
          <input
            type="checkbox"
            className="h-4 w-4 cursor-pointer"
            aria-label={`Select ${r.product_sku}`}
            checked={selectedIds.includes(r.id)}
            onChange={() => toggleSelect(r.id)}
            onClick={(e) => e.stopPropagation()}
          />
        ),
    },
    { key: 'urg', header: 'Priority', render: (r) => <StatusBadge status={r.urgency} /> },
    {
      key: 'prod',
      header: 'Product & Branch',
      render: (r) => (
        <div>
          <p className="font-medium">{r.product_name}</p>
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <CopyableCode value={r.product_sku} />
            <span>· {r.branch_name}</span>
          </div>
        </div>
      ),
    },
    { key: 'avail', header: 'Avail / Projected', align: 'right', render: (r) => `${formatNumber(r.available_qty, 0)} / ${formatNumber(r.effective_projected_qty, 0)}` },
    { key: 'demand', header: 'Daily Demand / Cover', align: 'right', render: (r) => `${formatNumber(r.avg_daily_demand, 2)}/d · ${formatNumber(r.stock_coverage_days, 1)}d` },
    { key: 'rop', header: 'Dynamic ROP', align: 'right', render: (r) => formatNumber(r.dynamic_reorder_point, 0) },
    {
      key: 'sug',
      header: 'Suggested Order',
      align: 'right',
      render: (r) => (
        <div>
          <p className="font-semibold text-primary dark:text-gold">{formatNumber(r.suggested_qty, 0)} units</p>
          <p className="text-[11px] text-muted-foreground">{r.supplier_name || 'No preferred supplier'}</p>
        </div>
      ),
    },
    {
      key: 'why',
      header: 'Explanation',
      align: 'right',
      render: (r) => (
        <Button size="sm" variant="ghost" onClick={(e) => { e.stopPropagation(); setExplainItem(r); }}>
          <Info className="h-4 w-4" /> Why
        </Button>
      ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Reorder Intelligence"
        description="Lead-time demand, safety stock, incoming POs, and in-transit supply analysis with transparent explanations."
        actions={
          <>
            <PermissionGate permission="reorders:generate">
              <Button variant="outline" onClick={() => generateMutation.mutate()} disabled={generateMutation.isPending}>
                <RefreshCw className={`h-4 w-4 ${generateMutation.isPending ? 'animate-spin' : ''}`} /> Recalculate Suggestions
              </Button>
            </PermissionGate>
            <PermissionGate permission="reorders:convert">
              <Button disabled={selectedIds.length === 0 || convertMutation.isPending} onClick={() => convertMutation.mutate()}>
                <ShoppingCart className="h-4 w-4" /> Convert {selectedIds.length} to Draft PO
              </Button>
            </PermissionGate>
          </>
        }
      />

      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        search={search}
        onSearchChange={setSearch}
        searchPlaceholder="Search SKU, product, branch..."
        filters={
          <SelectField value={urgency} onChange={(e) => setUrgency(e.target.value)} className="w-full sm:w-40">
            <option value="">All Signals</option>
            <option value="URGENT">Urgent Replenishment</option>
            <option value="REORDER">Below Reorder Point</option>
            <option value="EXCESS">Excess Inventory</option>
          </SelectField>
        }
      />

      <Dialog open={!!explainItem} onOpenChange={(o) => !o && setExplainItem(null)}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-gold shrink-0" /> Replenishment Calculation — {explainItem?.product_sku}
            </DialogTitle>
          </DialogHeader>
          {explainItem && (
            <div className="space-y-4 text-sm min-w-0">
              <p className="rounded-md border bg-secondary/40 p-3 leading-relaxed">{explainItem.explanation}</p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs">
                <div className="p-2 border rounded">Available Sellable: <strong>{formatNumber(explainItem.available_qty, 0)}</strong></div>
                <div className="p-2 border rounded">Incoming + In-Transit: <strong>{formatNumber(Number(explainItem.incoming_qty) + Number(explainItem.in_transit_qty), 0)}</strong></div>
                <div className="p-2 border rounded">Avg Daily Demand: <strong>{formatNumber(explainItem.avg_daily_demand, 2)}/day</strong></div>
                <div className="p-2 border rounded">Lead-Time Demand ({explainItem.lead_time_days}d): <strong>{formatNumber(explainItem.lead_time_demand, 1)}</strong></div>
                <div className="p-2 border rounded">Dynamic Reorder Point: <strong>{formatNumber(explainItem.dynamic_reorder_point, 0)}</strong></div>
                <div className="p-2 border rounded">Est. Order Cost: <strong>{formatCurrency(Number(explainItem.suggested_qty) * Number(explainItem.estimated_unit_cost || 0))}</strong></div>
              </div>
              <pre className="rounded-md bg-secondary/50 p-3 text-[11px] font-mono overflow-x-auto">
                {JSON.stringify(explainItem.calculation_breakdown, null, 2)}
              </pre>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
