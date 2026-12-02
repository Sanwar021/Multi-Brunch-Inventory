import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Ban, CheckCircle, ShieldAlert } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { InventoryBatch, PageResult, StockLedgerEntry } from '@/types/api';
import { formatCurrency, formatDateTime, formatNumber } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, KpiCard, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { SelectField } from '@/components/ui/input';

export function BatchesPage() {
  const navigate = useNavigate();
  const { selectedBranchId } = useApp();
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['batches', selectedBranchId, search, status, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '25' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      return apiRequest<PageResult<InventoryBatch>>(`/batches?${qs.toString()}`);
    },
  });

  const columns: ColumnDef<InventoryBatch>[] = [
    { key: 'batch', header: 'Batch / Lot #', render: (r) => <CopyableCode value={r.batch_number} /> },
    {
      key: 'prod',
      header: 'Product',
      render: (r) => (
        <div>
          <p className="font-medium">{r.product_name}</p>
          <p className="text-xs font-mono text-muted-foreground">{r.product_sku}</p>
        </div>
      ),
    },
    { key: 'loc', header: 'Branch / Warehouse', render: (r) => `${r.branch_name} · ${r.warehouse_name}` },
    {
      key: 'exp',
      header: 'Expiry Date',
      render: (r) =>
        r.expiry_date ? (
          <div>
            <p className="font-mono text-xs">{r.expiry_date}</p>
            {r.days_to_expiry !== null && r.days_to_expiry !== undefined && (
              <p className={`text-[11px] ${r.days_to_expiry < 0 ? 'text-destructive font-semibold' : r.days_to_expiry <= 30 ? 'text-amber-600 dark:text-[#D39B63]' : 'text-muted-foreground'}`}>
                {r.days_to_expiry < 0 ? `${Math.abs(r.days_to_expiry)}d expired` : `${r.days_to_expiry}d left`}
              </p>
            )}
          </div>
        ) : (
          'No expiry'
        ),
    },
    { key: 'avail', header: 'Available / On-Hand', align: 'right', render: (r) => `${formatNumber(r.available_qty, 0)} / ${formatNumber(r.on_hand_qty, 0)}` },
    { key: 'quar', header: 'Quarantined', align: 'right', render: (r) => formatNumber(r.quarantined_qty, 0) },
    { key: 'cost', header: 'Unit Cost', align: 'right', render: (r) => formatCurrency(r.unit_cost) },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Batch & Lot Inventory"
        description="Complete batch traceability, supplier provenance, FEFO expiry control, and quarantine status."
      />
      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        onRowClick={(r) => navigate(`/inventory/batches/${r.id}`)}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search batch #, SKU, or product..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-40">
            <option value="">All Statuses</option>
            <option value="ACTIVE">Active</option>
            <option value="QUARANTINED">Quarantined</option>
            <option value="EXPIRED">Expired</option>
            <option value="RECALLED">Recalled</option>
            <option value="DEPLETED">Depleted</option>
          </SelectField>
        }
      />
    </div>
  );
}

export function BatchDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [actionMode, setActionMode] = useState<'quarantine' | 'recall' | 'release' | null>(null);

  const { data: batch, isLoading } = useQuery({
    queryKey: ['batch', id],
    queryFn: () => apiRequest<InventoryBatch>(`/batches/${id}`),
    enabled: !!id,
  });

  const { data: ledger } = useQuery({
    queryKey: ['batch-ledger', id],
    queryFn: () => apiRequest<PageResult<StockLedgerEntry>>(`/stock-ledger?batch_id=${id}&page_size=50`),
    enabled: !!id,
  });

  const actionMutation = useMutation({
    mutationFn: ({ mode, reason }: { mode: 'quarantine' | 'recall' | 'release'; reason: string }) =>
      apiRequest<InventoryBatch>(`/batches/${id}/${mode}`, { method: 'POST', body: { reason } }),
    onSuccess: (b) => {
      notify('success', 'Batch status updated', `Batch ${b.batch_number} is now ${b.status}`);
      setActionMode(null);
      void qc.invalidateQueries({ queryKey: ['batch', id] });
      void qc.invalidateQueries({ queryKey: ['batch-ledger', id] });
    },
    onError: (err) => notify('error', 'Action blocked', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !batch) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground">
        <Link to="/inventory/batches" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Batches
        </Link>
      </div>

      <PageHeader
        title={`Batch ${batch.batch_number}`}
        description={`${batch.product_sku} — ${batch.product_name} · ${batch.branch_name} / ${batch.warehouse_name}`}
        actions={
          <PermissionGate permission="batches:manage">
            {batch.status === 'ACTIVE' && (
              <>
                <Button variant="outline" onClick={() => setActionMode('quarantine')}>
                  <ShieldAlert className="h-4 w-4" /> Quarantine
                </Button>
                <Button variant="destructive" onClick={() => setActionMode('recall')}>
                  <Ban className="h-4 w-4" /> Recall Batch
                </Button>
              </>
            )}
            {batch.status === 'QUARANTINED' && (
              <Button onClick={() => setActionMode('release')}>
                <CheckCircle className="h-4 w-4" /> Release Quarantine
              </Button>
            )}
          </PermissionGate>
        }
      />

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard title="Available Sellable" value={formatNumber(batch.available_qty, 0)} highlight />
        <KpiCard title="On-Hand / Initial" value={`${formatNumber(batch.on_hand_qty, 0)} / ${formatNumber(batch.initial_qty, 0)}`} />
        <KpiCard title="Quarantined" value={formatNumber(batch.quarantined_qty, 0)} />
        <KpiCard title="Expiry Date" value={batch.expiry_date || 'N/A'} subtitle={`Mfg: ${batch.manufacturing_date || 'N/A'}`} />
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex flex-wrap items-center justify-between gap-2 text-sm">
            <span>Provenance &amp; Status</span>
            <StatusBadge status={batch.status} />
          </CardTitle>
        </CardHeader>
        <CardContent className="grid sm:grid-cols-3 gap-4 text-sm">
          <div><p className="text-xs text-muted-foreground">Supplier</p><p className="font-medium">{batch.supplier_name || '—'}</p></div>
          <div><p className="text-xs text-muted-foreground">Origin GRN</p><p className="font-mono">{batch.grn_number || '—'}</p></div>
          <div><p className="text-xs text-muted-foreground">Unit Cost</p><p className="font-mono">{formatCurrency(batch.unit_cost)}</p></div>
          {batch.quarantine_reason && <div className="sm:col-span-3 text-xs text-amber-700 dark:text-[#D39B63]">Quarantine Note: {batch.quarantine_reason}</div>}
          {batch.recall_reason && <div className="sm:col-span-3 text-xs text-destructive">Recall Reason: {batch.recall_reason}</div>}
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle className="text-sm">Batch Transaction History</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">Txn #</th>
                <th className="px-4 py-2.5 text-left">Timestamp</th>
                <th className="px-4 py-2.5 text-left">Type / Bucket</th>
                <th className="px-4 py-2.5 text-right">Qty Change</th>
                <th className="px-4 py-2.5 text-right">Balance After</th>
                <th className="px-4 py-2.5 text-left">Reason</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(ledger?.items || []).map((le) => (
                <tr key={le.id}>
                  <td className="px-4 py-2.5"><CopyableCode value={le.transaction_number} /></td>
                  <td className="px-4 py-2.5 text-xs text-muted-foreground">{formatDateTime(le.transaction_date)}</td>
                  <td className="px-4 py-2.5 text-xs">{le.transaction_type} ({le.balance_bucket})</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-mono">{formatNumber(le.quantity_change, 2)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-mono">{formatNumber(le.balance_after, 2)}</td>
                  <td className="px-4 py-2.5 text-xs text-muted-foreground">{le.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={!!actionMode}
        onOpenChange={(o) => !o && setActionMode(null)}
        title={actionMode === 'quarantine' ? 'Quarantine Batch' : actionMode === 'recall' ? 'Recall Batch' : 'Release Batch from Quarantine'}
        description={
          actionMode === 'release'
            ? 'Moves quarantined stock back into active on-hand sellable stock if expiry date is still valid.'
            : 'Moves all on-hand stock for this batch into the QUARANTINED bucket and blocks normal allocation.'
        }
        confirmLabel={actionMode === 'release' ? 'Release Batch' : actionMode === 'recall' ? 'Confirm Recall' : 'Quarantine Batch'}
        destructive={actionMode === 'recall'}
        requireReason={actionMode !== 'release'}
        loading={actionMutation.isPending}
        onConfirm={(reason) => actionMode && actionMutation.mutate({ mode: actionMode, reason: reason || 'Released after QC check' })}
      />
    </div>
  );
}
