import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Plus, Send, X } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, InventoryBatch, PageResult, Product, StockAdjustment, Warehouse } from '@/types/api';
import { formatCurrency, formatNumber, generateIdempotencyKey } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

export function AdjustmentsPage() {
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [modalOpen, setModalOpen] = useState(false);
  const [rejectTarget, setRejectTarget] = useState<StockAdjustment | null>(null);
  const [postTarget, setPostTarget] = useState<StockAdjustment | null>(null);

  const [form, setForm] = useState({
    branch_id: '', warehouse_id: '', product_id: '', batch_id: '',
    adjustment_type: 'DECREASE', quantity: '1', reason: '', submit_immediately: true,
  });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: productsPage } = useQuery({ queryKey: ['products-select'], queryFn: () => apiRequest<PageResult<Product>>('/products?page_size=200&is_active=true') });
  const { data: batchesPage } = useQuery({
    queryKey: ['adj-batches', form.warehouse_id, form.product_id],
    queryFn: () => apiRequest<PageResult<InventoryBatch>>(`/batches?warehouse_id=${form.warehouse_id}&product_id=${form.product_id}&page_size=50`),
    enabled: !!form.warehouse_id && !!form.product_id,
  });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['adjustments', selectedBranchId, search, status, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      return apiRequest<PageResult<StockAdjustment>>(`/stock-adjustments?${qs.toString()}`);
    },
  });

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<StockAdjustment>('/stock-adjustments', {
        method: 'POST',
        body: { ...form, batch_id: form.batch_id || null },
      }),
    onSuccess: (a) => {
      notify('success', 'Adjustment recorded', `${a.adjustment_number} (${a.status})`);
      setModalOpen(false);
      void qc.invalidateQueries({ queryKey: ['adjustments'] });
    },
    onError: (err) => notify('error', 'Creation failed', err instanceof Error ? err.message : 'Error'),
  });

  const approveMutation = useMutation({
    mutationFn: (id: string) => apiRequest<StockAdjustment>(`/stock-adjustments/${id}/approve`, { method: 'POST' }),
    onSuccess: () => {
      notify('success', 'Adjustment approved');
      void qc.invalidateQueries({ queryKey: ['adjustments'] });
    },
    onError: (err) => notify('error', 'Approval failed', err instanceof Error ? err.message : 'Error'),
  });

  const rejectMutation = useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      apiRequest<StockAdjustment>(`/stock-adjustments/${id}/reject`, { method: 'POST', body: { reason } }),
    onSuccess: () => {
      notify('success', 'Adjustment rejected');
      setRejectTarget(null);
      void qc.invalidateQueries({ queryKey: ['adjustments'] });
    },
    onError: (err) => notify('error', 'Rejection failed', err instanceof Error ? err.message : 'Error'),
  });

  const postMutation = useMutation({
    mutationFn: (id: string) =>
      apiRequest<StockAdjustment>(`/stock-adjustments/${id}/post`, {
        method: 'POST',
        idempotencyKey: generateIdempotencyKey(),
      }),
    onSuccess: (a) => {
      notify('success', 'Adjustment posted to ledger', `${a.adjustment_number} applied atomically.`);
      setPostTarget(null);
      void qc.invalidateQueries({ queryKey: ['adjustments'] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
    },
    onError: (err) => notify('error', 'Posting blocked', err instanceof Error ? err.message : 'Error'),
  });

  const columns: ColumnDef<StockAdjustment>[] = [
    { key: 'num', header: 'Adj #', render: (r) => <CopyableCode value={r.adjustment_number} /> },
    { key: 'loc', header: 'Branch / Warehouse', render: (r) => <span className="text-xs">{r.branch_name} · {r.warehouse_name}</span> },
    { key: 'prod', header: 'Product', render: (r) => <div><p className="font-medium">{r.product_name}</p><p className="text-xs font-mono text-muted-foreground">{r.product_sku} {r.batch_number ? `· ${r.batch_number}` : ''}</p></div> },
    { key: 'type', header: 'Type', render: (r) => <span className="text-xs font-medium">{r.adjustment_type}</span> },
    { key: 'qty', header: 'Qty', align: 'right', render: (r) => formatNumber(r.quantity, 0) },
    { key: 'val', header: 'Impact Value', align: 'right', render: (r) => formatCurrency(r.total_cost) },
    { key: 'reason', header: 'Reason', render: (r) => <span className="text-xs text-muted-foreground max-w-[200px] truncate block">{r.reason}</span> },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
    {
      key: 'act',
      header: 'Actions',
      align: 'right',
      render: (r) => (
        <div className="flex justify-end gap-1">
          {(r.status === 'DRAFT' || r.status === 'SUBMITTED') && (
            <PermissionGate permission="inventory:approve_adjustment">
              <Button size="sm" variant="outline" className="min-w-[44px] sm:min-w-0" onClick={() => approveMutation.mutate(r.id)} title="Approve" aria-label="Approve adjustment"><Check className="h-3.5 w-3.5" /></Button>
              <Button size="sm" variant="ghost" className="min-w-[44px] sm:min-w-0" onClick={() => setRejectTarget(r)} title="Reject" aria-label="Reject adjustment"><X className="h-3.5 w-3.5 text-destructive" /></Button>
            </PermissionGate>
          )}
          {(r.status === 'APPROVED' || (!r.requires_approval && (r.status === 'DRAFT' || r.status === 'SUBMITTED'))) && (
            <PermissionGate permission="inventory:approve_adjustment">
              <Button size="sm" onClick={() => setPostTarget(r)}><Send className="h-3.5 w-3.5" /> Post</Button>
            </PermissionGate>
          )}
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Stock Adjustments"
        description="Controlled damage, loss, expiry write-off, and correction entries backed by approval workflows."
        actions={
          <PermissionGate permission="inventory:adjust">
            <Button onClick={() => setModalOpen(true)}><Plus className="h-4 w-4" /> New Adjustment</Button>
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
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search adj #, SKU, or reason..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-40">
            <option value="">All Statuses</option>
            {['DRAFT', 'SUBMITTED', 'APPROVED', 'POSTED', 'REJECTED'].map((s) => <option key={s} value={s}>{s}</option>)}
          </SelectField>
        }
      />

      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Create Stock Adjustment</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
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
            </div>
            <div className="space-y-1">
              <Label>Product *</Label>
              <SelectField required value={form.product_id} onChange={(e) => setForm({ ...form, product_id: e.target.value, batch_id: '' })}>
                <option value="">Select product...</option>
                {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
              </SelectField>
            </div>
            {(batchesPage?.items.length || 0) > 0 && (
              <div className="space-y-1">
                <Label>Batch (Required for batch-tracked SKUs)</Label>
                <SelectField value={form.batch_id} onChange={(e) => setForm({ ...form, batch_id: e.target.value })}>
                  <option value="">Select batch...</option>
                  {batchesPage!.items.map((b) => <option key={b.id} value={b.id}>{b.batch_number} (On-hand: {formatNumber(b.on_hand_qty, 0)})</option>)}
                </SelectField>
              </div>
            )}
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label>Adjustment Type *</Label>
                <SelectField value={form.adjustment_type} onChange={(e) => setForm({ ...form, adjustment_type: e.target.value })}>
                  <option value="DECREASE">Decrease</option>
                  <option value="INCREASE">Increase</option>
                  <option value="DAMAGE">Damage</option>
                  <option value="LOSS">Loss / Shrinkage</option>
                  <option value="EXPIRY_WRITE_OFF">Expiry Write-Off</option>
                </SelectField>
              </div>
              <div className="space-y-1"><Label>Quantity *</Label><Input type="number" step="0.01" min="0.01" required value={form.quantity} onChange={(e) => setForm({ ...form, quantity: e.target.value })} /></div>
            </div>
            <div className="space-y-1"><Label>Audit Reason *</Label><Textarea required value={form.reason} onChange={(e) => setForm({ ...form, reason: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>{createMutation.isPending ? 'Saving...' : 'Submit Adjustment'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={!!rejectTarget}
        onOpenChange={(o) => !o && setRejectTarget(null)}
        title={`Reject ${rejectTarget?.adjustment_number || ''}`}
        description="Provide a rejection reason for the audit trail."
        confirmLabel="Reject Adjustment"
        destructive
        requireReason
        loading={rejectMutation.isPending}
        onConfirm={(reason) => rejectTarget && rejectMutation.mutate({ id: rejectTarget.id, reason })}
      />

      <ConfirmActionDialog
        open={!!postTarget}
        onOpenChange={(o) => !o && setPostTarget(null)}
        title={`Post Adjustment ${postTarget?.adjustment_number || ''}`}
        description="Posting creates an immutable stock ledger entry and updates warehouse balances immediately."
        confirmLabel="Post to Stock Ledger"
        loading={postMutation.isPending}
        onConfirm={() => postTarget && postMutation.mutate(postTarget.id)}
      />
    </div>
  );
}
