import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Check, FileDown, PackageCheck, Plus, Printer, Send, Trash2, Truck, X } from 'lucide-react';
import { apiRequest, downloadFile } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, InventoryBatch, PageResult, Product, StockTransfer, Warehouse } from '@/types/api';
import { formatDateTime, formatNumber, generateIdempotencyKey } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

export function TransfersPage({ inTransitOnly = false }: { inTransitOnly?: boolean }) {
  const navigate = useNavigate();
  const { selectedBranchId } = useApp();
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState(inTransitOnly ? 'DISPATCHED' : '');
  const [page, setPage] = useState(1);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['transfers', selectedBranchId, search, status, page, inTransitOnly],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      return apiRequest<PageResult<StockTransfer>>(`/stock-transfers?${qs.toString()}`);
    },
  });

  const columns: ColumnDef<StockTransfer>[] = [
    { key: 'num', header: 'Transfer #', render: (r) => <CopyableCode value={r.transfer_number} /> },
    { key: 'src', header: 'Source', render: (r) => <div><p className="font-medium text-xs">{r.source_branch_name}</p><p className="text-xs text-muted-foreground">{r.source_warehouse_name}</p></div> },
    { key: 'dst', header: 'Destination', render: (r) => <div><p className="font-medium text-xs">{r.destination_branch_name}</p><p className="text-xs text-muted-foreground">{r.destination_warehouse_name}</p></div> },
    { key: 'ref', header: 'Dispatch Ref', render: (r) => <span className="font-mono text-xs">{r.dispatch_reference || '—'}</span> },
    { key: 'date', header: 'Created', render: (r) => <span className="text-xs text-muted-foreground">{formatDateTime(r.created_at)}</span> },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title={inTransitOnly ? 'In-Transit Inventory' : 'Multi-Branch Stock Transfers'}
        description={
          inTransitOnly
            ? 'Dispatched stock transfers currently in transit awaiting destination receipt.'
            : 'Inter-branch and inter-warehouse stock movements preserving batch traceability and zero stock loss.'
        }
        actions={
          <PermissionGate permission="transfers:write">
            <Button onClick={() => navigate('/transfers/new')}><Plus className="h-4 w-4" /> Create Transfer</Button>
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
        onRowClick={(r) => navigate(`/transfers/${r.id}`)}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search TRF-#, branch, dispatch ref..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          !inTransitOnly && (
            <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-44">
              <option value="">All Statuses</option>
              {['DRAFT', 'SUBMITTED', 'APPROVED', 'DISPATCHED', 'PARTIALLY_RECEIVED', 'RECEIVED', 'CLOSED', 'REJECTED', 'CANCELLED'].map((s) => (
                <option key={s} value={s}>{s.replace(/_/g, ' ')}</option>
              ))}
            </SelectField>
          )
        }
      />
    </div>
  );
}

export function CreateTransferPage() {
  const navigate = useNavigate();
  const { notify } = useApp();
  const qc = useQueryClient();

  const [form, setForm] = useState({
    source_branch_id: '', source_warehouse_id: '',
    destination_branch_id: '', destination_warehouse_id: '',
    notes: '',
    items: [{ product_id: '', source_batch_id: '', requested_qty: '1', notes: '' }],
  });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: productsPage } = useQuery({ queryKey: ['products-select'], queryFn: () => apiRequest<PageResult<Product>>('/products?page_size=200&is_active=true') });

  const { data: sourceBatches } = useQuery({
    queryKey: ['transfer-src-batches', form.source_warehouse_id],
    queryFn: () => apiRequest<PageResult<InventoryBatch>>(`/batches?warehouse_id=${form.source_warehouse_id}&status=ACTIVE&page_size=200`),
    enabled: !!form.source_warehouse_id,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<StockTransfer>('/stock-transfers', {
        method: 'POST',
        body: {
          ...form,
          items: form.items.map((it) => ({
            product_id: it.product_id,
            source_batch_id: it.source_batch_id || null,
            requested_qty: it.requested_qty,
            notes: it.notes,
          })),
        },
      }),
    onSuccess: (tr) => {
      notify('success', 'Draft transfer created', tr.transfer_number);
      void qc.invalidateQueries({ queryKey: ['transfers'] });
      navigate(`/transfers/${tr.id}`);
    },
    onError: (err) => notify('error', 'Transfer validation failed', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground">
        <Link to="/transfers" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Transfers
        </Link>
      </div>
      <PageHeader title="Create Stock Transfer" description="Move inventory between warehouses and branches with batch traceability." />

      <Card>
        <CardContent className="pt-6">
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-5">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1">
                <Label>Source Branch *</Label>
                <SelectField required value={form.source_branch_id} onChange={(e) => setForm({ ...form, source_branch_id: e.target.value, source_warehouse_id: '' })}>
                  <option value="">Select source branch...</option>
                  {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Source Warehouse *</Label>
                <SelectField required value={form.source_warehouse_id} onChange={(e) => setForm({ ...form, source_warehouse_id: e.target.value })}>
                  <option value="">Select source warehouse...</option>
                  {warehouses.filter((w) => w.branch_id === form.source_branch_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Destination Branch *</Label>
                <SelectField required value={form.destination_branch_id} onChange={(e) => setForm({ ...form, destination_branch_id: e.target.value, destination_warehouse_id: '' })}>
                  <option value="">Select destination branch...</option>
                  {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Destination Warehouse *</Label>
                <SelectField required value={form.destination_warehouse_id} onChange={(e) => setForm({ ...form, destination_warehouse_id: e.target.value })}>
                  <option value="">Select destination warehouse...</option>
                  {warehouses.filter((w) => w.branch_id === form.destination_branch_id && w.id !== form.source_warehouse_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
                </SelectField>
              </div>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <Label>Transfer Lines *</Label>
                <Button type="button" size="sm" variant="outline" onClick={() => setForm((f) => ({ ...f, items: [...f.items, { product_id: '', source_batch_id: '', requested_qty: '1', notes: '' }] }))}>
                  <Plus className="h-3.5 w-3.5" /> Add Product
                </Button>
              </div>
              {form.items.map((it, idx) => {
                const prod = (productsPage?.items || []).find((p) => p.id === it.product_id);
                const matchingBatches = (sourceBatches?.items || []).filter((b) => b.product_id === it.product_id && Number(b.available_qty) > 0);
                return (
                  <div key={idx} className="grid grid-cols-2 sm:grid-cols-12 gap-2.5 sm:gap-2 items-end border rounded-md p-3 bg-secondary/20">
                    <div className="col-span-2 sm:col-span-5 space-y-1">
                      <Label>Product *</Label>
                      <SelectField required value={it.product_id} onChange={(e) => {
                        const next = [...form.items]; next[idx].product_id = e.target.value; next[idx].source_batch_id = ''; setForm({ ...form, items: next });
                      }}>
                        <option value="">Select SKU...</option>
                        {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
                      </SelectField>
                    </div>
                    <div className="col-span-2 sm:col-span-4 space-y-1">
                      <Label>Source Batch {prod?.track_batch ? '*' : '(Optional)'}</Label>
                      <SelectField required={!!prod?.track_batch} value={it.source_batch_id} onChange={(e) => {
                        const next = [...form.items]; next[idx].source_batch_id = e.target.value; setForm({ ...form, items: next });
                      }}>
                        <option value="">{prod?.track_batch ? 'Select batch...' : 'No batch'}</option>
                        {matchingBatches.map((b) => (
                          <option key={b.id} value={b.id}>
                            {b.batch_number} (Avail: {formatNumber(b.available_qty, 0)}{b.expiry_date ? `, Exp ${b.expiry_date}` : ''})
                          </option>
                        ))}
                      </SelectField>
                    </div>
                    <div className="col-span-1 sm:col-span-2 space-y-1">
                      <Label>Qty *</Label>
                      <Input type="number" step="0.01" min="0.01" required value={it.requested_qty} onChange={(e) => {
                        const next = [...form.items]; next[idx].requested_qty = e.target.value; setForm({ ...form, items: next });
                      }} />
                    </div>
                    <div className="col-span-1 sm:col-span-1 flex justify-end">
                      {form.items.length > 1 && (
                        <Button type="button" size="icon" variant="ghost" aria-label="Remove transfer line" onClick={() => setForm((f) => ({ ...f, items: f.items.filter((_, i) => i !== idx) }))}>
                          <Trash2 className="h-4 w-4 text-destructive" />
                        </Button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>

            <div className="space-y-1"><Label>Transfer Notes</Label><Textarea value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => navigate('/transfers')}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>{createMutation.isPending ? 'Creating...' : 'Create Draft Transfer'}</Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}

export function TransferDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();

  const [reasonModal, setReasonModal] = useState<'reject' | 'cancel' | 'close' | null>(null);
  const [dispatchOpen, setDispatchOpen] = useState(false);
  const [dispatchRef, setDispatchRef] = useState('');
  const [receiveOpen, setReceiveOpen] = useState(false);
  const [recvLines, setRecvLines] = useState<Record<string, { accepted: string; damaged: string; shortage: string }>>({});

  const { data: tr, isLoading } = useQuery({
    queryKey: ['transfer', id],
    queryFn: () => apiRequest<StockTransfer>(`/stock-transfers/${id}`),
    enabled: !!id,
  });

  const transitionMutation = useMutation({
    mutationFn: ({ action, reason }: { action: string; reason?: string }) =>
      apiRequest<StockTransfer>(`/stock-transfers/${id}/${action}`, { method: 'POST', body: { reason: reason || '', notes: reason || '' } }),
    onSuccess: (updated) => {
      notify('success', `Transfer ${updated.transfer_number} updated`, `Status is now ${updated.status}`);
      setReasonModal(null);
      void qc.invalidateQueries({ queryKey: ['transfer', id] });
      void qc.invalidateQueries({ queryKey: ['transfers'] });
    },
    onError: (err) => notify('error', 'Action blocked', err instanceof Error ? err.message : 'Error'),
  });

  const dispatchMutation = useMutation({
    mutationFn: () =>
      apiRequest<StockTransfer>(`/stock-transfers/${id}/dispatch`, {
        method: 'POST',
        body: { dispatch_reference: dispatchRef },
        idempotencyKey: generateIdempotencyKey(),
      }),
    onSuccess: () => {
      notify('success', 'Transfer dispatched', 'Source stock deducted and moved into IN_TRANSIT.');
      setDispatchOpen(false);
      void qc.invalidateQueries({ queryKey: ['transfer', id] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
    },
    onError: (err) => notify('error', 'Dispatch blocked', err instanceof Error ? err.message : 'Error'),
  });

  const receiveMutation = useMutation({
    mutationFn: () => {
      const items = (tr?.items || [])
        .filter((it) => Number(it.remaining_in_transit_qty) > 0)
        .map((it) => {
          const entry = recvLines[it.id] || { accepted: it.remaining_in_transit_qty, damaged: '0', shortage: '0' };
          return {
            transfer_item_id: it.id,
            accepted_qty: entry.accepted || '0',
            damaged_qty: entry.damaged || '0',
            shortage_qty: entry.shortage || '0',
          };
        });
      return apiRequest<StockTransfer>(`/stock-transfers/${id}/receive`, {
        method: 'POST',
        body: { items },
        idempotencyKey: generateIdempotencyKey(),
      });
    },
    onSuccess: (updated) => {
      notify('success', 'Transfer receipt posted', `Status is now ${updated.status}. Batch identity preserved.`);
      setReceiveOpen(false);
      void qc.invalidateQueries({ queryKey: ['transfer', id] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
    },
    onError: (err) => notify('error', 'Receive blocked', err instanceof Error ? err.message : 'Error'),
  });

  const openReceiveDialog = () => {
    if (!tr?.items) return;
    const init: Record<string, { accepted: string; damaged: string; shortage: string }> = {};
    for (const it of tr.items) {
      if (Number(it.remaining_in_transit_qty) > 0) {
        init[it.id] = { accepted: it.remaining_in_transit_qty, damaged: '0', shortage: '0' };
      }
    }
    setRecvLines(init);
    setReceiveOpen(true);
  };

  if (isLoading || !tr) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground no-print">
        <Link to="/transfers" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Transfers
        </Link>
      </div>

      <PageHeader
        title={`Transfer ${tr.transfer_number}`}
        description={`${tr.source_branch_name} (${tr.source_warehouse_name}) → ${tr.destination_branch_name} (${tr.destination_warehouse_name})`}
        actions={
          <>
            <StatusBadge status={tr.status} />
            <Button variant="outline" size="sm" onClick={() => window.print()}><Printer className="h-4 w-4" /> Print</Button>
            <Button variant="outline" size="sm" onClick={() => void downloadFile(`/stock-transfers/${tr.id}/pdf`, `${tr.transfer_number}.pdf`)}>
              <FileDown className="h-4 w-4" /> PDF
            </Button>
            {tr.status === 'DRAFT' && (
              <PermissionGate permission="transfers:write">
                <Button size="sm" onClick={() => transitionMutation.mutate({ action: 'submit' })}><Send className="h-4 w-4" /> Submit</Button>
              </PermissionGate>
            )}
            {tr.status === 'SUBMITTED' && (
              <PermissionGate permission="transfers:approve">
                <Button size="sm" onClick={() => transitionMutation.mutate({ action: 'approve' })}><Check className="h-4 w-4" /> Approve</Button>
                <Button size="sm" variant="destructive" onClick={() => setReasonModal('reject')}><X className="h-4 w-4" /> Reject</Button>
              </PermissionGate>
            )}
            {tr.status === 'APPROVED' && (
              <PermissionGate permission="transfers:dispatch">
                <Button size="sm" onClick={() => setDispatchOpen(true)}><Truck className="h-4 w-4" /> Dispatch Stock</Button>
              </PermissionGate>
            )}
            {(tr.status === 'DISPATCHED' || tr.status === 'PARTIALLY_RECEIVED') && (
              <PermissionGate permission="transfers:receive">
                <Button size="sm" onClick={openReceiveDialog}><PackageCheck className="h-4 w-4" /> Receive Goods</Button>
              </PermissionGate>
            )}
            {(tr.status === 'RECEIVED' || tr.status === 'PARTIALLY_RECEIVED') && (
              <PermissionGate permission="transfers:approve">
                <Button size="sm" variant="outline" onClick={() => setReasonModal('close')}>Close Transfer</Button>
              </PermissionGate>
            )}
            {(tr.status === 'DRAFT' || tr.status === 'SUBMITTED' || tr.status === 'APPROVED') && (
              <PermissionGate permission="transfers:write">
                <Button size="sm" variant="ghost" onClick={() => setReasonModal('cancel')}>Cancel</Button>
              </PermissionGate>
            )}
          </>
        }
      />

      <Card>
        <CardHeader><CardTitle className="text-sm">Transfer Line Items &amp; Conservation Tracking</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">SKU &amp; Product</th>
                <th className="px-4 py-2.5 text-left">Batch</th>
                <th className="px-4 py-2.5 text-right">Requested</th>
                <th className="px-4 py-2.5 text-right">Dispatched</th>
                <th className="px-4 py-2.5 text-right">Received</th>
                <th className="px-4 py-2.5 text-right">Damaged / Short</th>
                <th className="px-4 py-2.5 text-right">In Transit</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(tr.items || []).map((it) => (
                <tr key={it.id}>
                  <td className="px-4 py-2.5"><p className="font-medium">{it.product_name}</p><p className="text-xs font-mono text-muted-foreground">{it.product_sku}</p></td>
                  <td className="px-4 py-2.5 font-mono text-xs">{it.batch_number || '—'}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(it.requested_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(it.dispatched_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums text-emerald-700 dark:text-[#91A58D] font-semibold">{formatNumber(it.received_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums text-destructive">{formatNumber(Number(it.damaged_qty) + Number(it.shortage_qty), 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-semibold">{formatNumber(it.remaining_in_transit_qty, 0)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      {/* Dispatch Dialog */}
      <Dialog open={dispatchOpen} onOpenChange={setDispatchOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Dispatch Transfer {tr.transfer_number}</DialogTitle></DialogHeader>
          <div className="space-y-3 text-sm">
            <p className="text-muted-foreground">Dispatching deducts stock from source warehouse ON_HAND and places it in destination IN_TRANSIT atomically.</p>
            <div className="space-y-1">
              <Label>Carrier / Tracking / Waybill Reference</Label>
              <Input value={dispatchRef} onChange={(e) => setDispatchRef(e.target.value)} placeholder="TRK-99201" />
            </div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setDispatchOpen(false)}>Cancel</Button>
              <Button onClick={() => dispatchMutation.mutate()} disabled={dispatchMutation.isPending}>
                {dispatchMutation.isPending ? 'Dispatching...' : 'Confirm Dispatch'}
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      {/* Receive Dialog */}
      <Dialog open={receiveOpen} onOpenChange={setReceiveOpen}>
        <DialogContent className="max-w-2xl">
          <DialogHeader><DialogTitle>Receive In-Transit Transfer {tr.transfer_number}</DialogTitle></DialogHeader>
          <div className="space-y-3">
            {(tr.items || []).filter((it) => Number(it.remaining_in_transit_qty) > 0).map((it) => {
              const vals = recvLines[it.id] || { accepted: it.remaining_in_transit_qty, damaged: '0', shortage: '0' };
              return (
                <div key={it.id} className="border rounded-md p-3 bg-secondary/20 space-y-2">
                  <div className="flex flex-wrap justify-between gap-1 text-xs font-semibold">
                    <span>{it.product_sku} — {it.product_name} {it.batch_number ? `(Lot ${it.batch_number})` : ''}</span>
                    <span>In Transit: {formatNumber(it.remaining_in_transit_qty, 0)}</span>
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    <div>
                      <Label>Accepted</Label>
                      <Input type="number" step="0.01" min="0" value={vals.accepted} onChange={(e) => setRecvLines((p) => ({ ...p, [it.id]: { ...vals, accepted: e.target.value } }))} />
                    </div>
                    <div>
                      <Label>Damaged</Label>
                      <Input type="number" step="0.01" min="0" value={vals.damaged} onChange={(e) => setRecvLines((p) => ({ ...p, [it.id]: { ...vals, damaged: e.target.value } }))} />
                    </div>
                    <div>
                      <Label>Shortage</Label>
                      <Input type="number" step="0.01" min="0" value={vals.shortage} onChange={(e) => setRecvLines((p) => ({ ...p, [it.id]: { ...vals, shortage: e.target.value } }))} />
                    </div>
                  </div>
                </div>
              );
            })}
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setReceiveOpen(false)}>Cancel</Button>
              <Button onClick={() => receiveMutation.mutate()} disabled={receiveMutation.isPending}>
                {receiveMutation.isPending ? 'Posting Receipt...' : 'Post Transfer Receipt'}
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={!!reasonModal}
        onOpenChange={(o) => !o && setReasonModal(null)}
        title={reasonModal === 'close' ? 'Close Transfer' : reasonModal === 'reject' ? 'Reject Transfer' : 'Cancel Transfer'}
        description="Confirm state transition for this transfer."
        confirmLabel="Confirm"
        destructive={reasonModal !== 'close'}
        requireReason={reasonModal !== 'close'}
        loading={transitionMutation.isPending}
        onConfirm={(reason) => reasonModal && transitionMutation.mutate({ action: reasonModal, reason })}
      />
    </div>
  );
}
