import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CheckCircle2, ClipboardCheck, Plus, Save, Send } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, InventoryCountSession, PageResult, ProductCategory, Warehouse } from '@/types/api';
import { formatDateTime, formatNumber } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

export function StockCountsPage() {
  const navigate = useNavigate();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [page, setPage] = useState(1);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState({ branch_id: '', warehouse_id: '', count_type: 'CYCLE', category_id: '', notes: '' });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: categories = [] } = useQuery({ queryKey: ['categories'], queryFn: () => apiRequest<ProductCategory[]>('/categories') });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['inventory-counts', selectedBranchId, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      return apiRequest<PageResult<InventoryCountSession>>(`/inventory-counts?${qs.toString()}`);
    },
  });

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<InventoryCountSession>('/inventory-counts', {
        method: 'POST',
        body: { ...form, category_id: form.category_id || null },
      }),
    onSuccess: (cs) => {
      notify('success', 'Count session initiated', `${cs.count_number} snapshot created.`);
      setModalOpen(false);
      void qc.invalidateQueries({ queryKey: ['inventory-counts'] });
      navigate(`/inventory/counts/${cs.id}`);
    },
    onError: (err) => notify('error', 'Failed to start count', err instanceof Error ? err.message : 'Error'),
  });

  const columns: ColumnDef<InventoryCountSession>[] = [
    { key: 'num', header: 'Count #', render: (r) => <CopyableCode value={r.count_number} /> },
    { key: 'loc', header: 'Branch / Warehouse', render: (r) => `${r.branch_name} · ${r.warehouse_name}` },
    { key: 'type', header: 'Type', render: (r) => r.count_type },
    { key: 'init', header: 'Initiated At', render: (r) => <span className="text-xs text-muted-foreground">{formatDateTime(r.initiated_at)}</span> },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Physical Stock Counts"
        description="Cycle and full warehouse stock counts with snapshot vs. concurrent live ledger delta tracking."
        actions={
          <PermissionGate permission="counts:write">
            <Button onClick={() => setModalOpen(true)}><Plus className="h-4 w-4" /> Initiate Stock Count</Button>
          </PermissionGate>
        }
      />

      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        onRowClick={(r) => navigate(`/inventory/counts/${r.id}`)}
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
      />

      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Initiate Stock Count Session</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Branch *</Label>
              <SelectField required value={form.branch_id} onChange={(e) => setForm({ ...form, branch_id: e.target.value, warehouse_id: '' })}>
                <option value="">Select branch...</option>
                {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
              </SelectField>
            </div>
            <div className="space-y-1">
              <Label>Warehouse *</Label>
              <SelectField required value={form.warehouse_id} onChange={(e) => setForm({ ...form, warehouse_id: e.target.value })}>
                <option value="">Select warehouse...</option>
                {warehouses.filter((w) => w.branch_id === form.branch_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label>Count Type *</Label>
                <SelectField value={form.count_type} onChange={(e) => setForm({ ...form, count_type: e.target.value })}>
                  <option value="CYCLE">Cycle Count</option>
                  <option value="FULL">Full Warehouse</option>
                  <option value="SPOT">Spot Check</option>
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Category Scope</Label>
                <SelectField value={form.category_id} onChange={(e) => setForm({ ...form, category_id: e.target.value })}>
                  <option value="">All Categories</option>
                  {categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </SelectField>
              </div>
            </div>
            <div className="space-y-1"><Label>Notes</Label><Textarea value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>{createMutation.isPending ? 'Creating...' : 'Create Session'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function StockCountDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [counts, setCounts] = useState<Record<string, string>>({});
  const [postConfirm, setPostConfirm] = useState(false);

  const { data: session, isLoading } = useQuery({
    queryKey: ['inventory-count', id],
    queryFn: () => apiRequest<InventoryCountSession>(`/inventory-counts/${id}`),
    enabled: !!id,
  });

  const recordMutation = useMutation({
    mutationFn: () => {
      const items = (session?.items || []).map((it) => ({
        count_item_id: it.id,
        counted_qty: counts[it.id] !== undefined ? counts[it.id] : (it.counted_qty ?? it.current_system_qty),
        notes: it.notes || '',
      }));
      return apiRequest<InventoryCountSession>(`/inventory-counts/${id}/record`, { method: 'POST', body: { items } });
    },
    onSuccess: () => {
      notify('success', 'Physical counts saved');
      void qc.invalidateQueries({ queryKey: ['inventory-count', id] });
    },
    onError: (err) => notify('error', 'Failed to save counts', err instanceof Error ? err.message : 'Error'),
  });

  const submitMutation = useMutation({
    mutationFn: () => apiRequest<InventoryCountSession>(`/inventory-counts/${id}/submit`, { method: 'POST' }),
    onSuccess: () => {
      notify('success', 'Count session submitted for posting');
      void qc.invalidateQueries({ queryKey: ['inventory-count', id] });
    },
    onError: (err) => notify('error', 'Submit failed', err instanceof Error ? err.message : 'Error'),
  });

  const postMutation = useMutation({
    mutationFn: () => apiRequest<InventoryCountSession>(`/inventory-counts/${id}/post`, { method: 'POST' }),
    onSuccess: () => {
      notify('success', 'Count variances posted to stock ledger');
      setPostConfirm(false);
      void qc.invalidateQueries({ queryKey: ['inventory-count', id] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
    },
    onError: (err) => notify('error', 'Posting failed', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !session) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;
  const editable = session.status === 'OPEN' || session.status === 'COUNTING';

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground">
        <Link to="/inventory/counts" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Stock Counts
        </Link>
      </div>

      <PageHeader
        title={`Stock Count ${session.count_number}`}
        description={`${session.branch_name} / ${session.warehouse_name} · Initiated ${formatDateTime(session.initiated_at)}`}
        actions={
          <>
            <StatusBadge status={session.status} />
            {editable && (
              <PermissionGate permission="counts:write">
                <Button variant="outline" onClick={() => recordMutation.mutate()} disabled={recordMutation.isPending}>
                  <Save className="h-4 w-4" /> Save Counts
                </Button>
                <Button onClick={() => submitMutation.mutate()} disabled={submitMutation.isPending}>
                  <Send className="h-4 w-4" /> Submit Variances
                </Button>
              </PermissionGate>
            )}
            {session.status === 'SUBMITTED' && (
              <PermissionGate permission="counts:post">
                <Button onClick={() => setPostConfirm(true)}>
                  <CheckCircle2 className="h-4 w-4" /> Post Adjustments to Ledger
                </Button>
              </PermissionGate>
            )}
          </>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle className="text-sm flex items-center gap-2"><ClipboardCheck className="h-4 w-4 text-gold" /> Count Sheet &amp; Variance Comparison</CardTitle>
          <CardDescription>Snapshot at initiation vs. current live system stock (accounts for concurrent movements during counting).</CardDescription>
        </CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">SKU &amp; Product</th>
                <th className="px-4 py-2.5 text-left">Batch</th>
                <th className="px-4 py-2.5 text-right">Start Snapshot</th>
                <th className="px-4 py-2.5 text-right">Live System</th>
                <th className="px-4 py-2.5 text-right">Counted Qty</th>
                <th className="px-4 py-2.5 text-right">Variance</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(session.items || []).map((it) => {
                const val = counts[it.id] !== undefined ? counts[it.id] : (it.counted_qty ?? '');
                const live = Number(it.system_qty_at_post ?? it.current_system_qty);
                const variance = it.variance_qty !== null && it.variance_qty !== undefined
                  ? Number(it.variance_qty)
                  : val !== '' ? Number(val) - live : null;

                return (
                  <tr key={it.id}>
                    <td className="px-4 py-2.5"><p className="font-medium">{it.product_name}</p><p className="text-xs font-mono text-muted-foreground">{it.product_sku}</p></td>
                    <td className="px-4 py-2.5 font-mono text-xs">{it.batch_number || '—'}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(it.system_qty_at_start, 0)}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(live, 0)}</td>
                    <td className="px-4 py-2.5 text-right min-w-[110px] sm:w-36">
                      {editable ? (
                        <Input
                          type="number"
                          step="0.01"
                          min="0"
                          className="h-10 sm:h-8 min-w-[96px] text-right font-mono"
                          value={val}
                          placeholder={formatNumber(live, 0)}
                          onChange={(e) => setCounts((prev) => ({ ...prev, [it.id]: e.target.value }))}
                        />
                      ) : (
                        <span className="font-mono font-semibold">{it.counted_qty ? formatNumber(it.counted_qty, 0) : '—'}</span>
                      )}
                    </td>
                    <td className="px-4 py-2.5 text-right tabular-nums font-mono font-semibold">
                      {variance === null ? '—' : variance === 0 ? '0' : (
                        <span className={variance > 0 ? 'text-emerald-700 dark:text-[#91A58D]' : 'text-destructive'}>
                          {variance > 0 ? `+${variance}` : variance}
                        </span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={postConfirm}
        onOpenChange={setPostConfirm}
        title={`Post Count Session ${session.count_number}`}
        description="Variances will be posted as auditable COUNT_ADJUSTMENT transactions on the immutable stock ledger."
        confirmLabel="Post Variances"
        loading={postMutation.isPending}
        onConfirm={() => postMutation.mutate()}
      />
    </div>
  );
}
