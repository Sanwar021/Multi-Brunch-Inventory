import { useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Check, FileDown, FilePlus2, Plus, Printer, Send, Trash2, X } from 'lucide-react';
import { apiRequest, downloadFile } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, PageResult, Product, PurchaseOrder, Supplier, Warehouse } from '@/types/api';
import { formatCurrency, formatNumber } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

export function PurchaseOrdersPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState(searchParams.get('search') || '');
  const [status, setStatus] = useState('');
  const [overdueOnly, setOverdueOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [createOpen, setCreateOpen] = useState(false);

  const [poForm, setPoForm] = useState({
    supplier_id: '', branch_id: '', warehouse_id: '', expected_delivery_date: '', notes: '',
    items: [{ product_id: '', ordered_qty: '10', unit_cost: '0', discount_pct: '0', tax_rate: '0' }],
  });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: suppliersPage } = useQuery({ queryKey: ['suppliers-select'], queryFn: () => apiRequest<PageResult<Supplier>>('/suppliers?status=ACTIVE&page_size=100') });
  const { data: productsPage } = useQuery({ queryKey: ['products-select'], queryFn: () => apiRequest<PageResult<Product>>('/products?page_size=200&is_active=true') });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['purchase-orders', selectedBranchId, search, status, overdueOnly, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      if (overdueOnly) qs.set('overdue', 'true');
      return apiRequest<PageResult<PurchaseOrder>>(`/purchase-orders?${qs.toString()}`);
    },
  });

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<PurchaseOrder>('/purchase-orders', {
        method: 'POST',
        body: {
          ...poForm,
          expected_delivery_date: poForm.expected_delivery_date || null,
        },
      }),
    onSuccess: (po) => {
      notify('success', 'Draft Purchase Order created', po.po_number);
      setCreateOpen(false);
      void qc.invalidateQueries({ queryKey: ['purchase-orders'] });
      navigate(`/procurement/purchase-orders/${po.id}`);
    },
    onError: (err) => notify('error', 'Failed to create PO', err instanceof Error ? err.message : 'Error'),
  });

  const columns: ColumnDef<PurchaseOrder>[] = [
    { key: 'num', header: 'PO #', render: (r) => <CopyableCode value={r.po_number} /> },
    { key: 'sup', header: 'Supplier', render: (r) => <span className="font-medium">{r.supplier_name}</span> },
    { key: 'dest', header: 'Destination', render: (r) => <span className="text-xs">{r.branch_name} · {r.warehouse_name}</span> },
    {
      key: 'dates',
      header: 'Order / Expected',
      render: (r) => (
        <div className="text-xs">
          <p>{r.order_date}</p>
          <p className={r.is_overdue ? 'text-destructive font-semibold' : 'text-muted-foreground'}>
            Due {r.expected_delivery_date || '—'} {r.is_overdue ? '(OVERDUE)' : ''}
          </p>
        </div>
      ),
    },
    { key: 'total', header: 'Grand Total', align: 'right', render: (r) => <span className="font-semibold">{formatCurrency(r.grand_total, r.currency)}</span> },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  const handleProductPick = (idx: number, prodId: string) => {
    const prod = (productsPage?.items || []).find((p) => p.id === prodId);
    setPoForm((prev) => {
      const next = [...prev.items];
      next[idx] = { ...next[idx], product_id: prodId, unit_cost: prod ? prod.purchase_price : '0', tax_rate: prod ? prod.tax_rate : '0' };
      return { ...prev, items: next };
    });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Purchase Orders"
        description="End-to-end procurement lifecycle: Draft → Submitted → Approved → Goods Receipt → Closed."
        actions={
          <PermissionGate permission="po:write">
            <Button onClick={() => setCreateOpen(true)}><Plus className="h-4 w-4" /> Create Purchase Order</Button>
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
        onRowClick={(r) => navigate(`/procurement/purchase-orders/${r.id}`)}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search PO #, supplier, or branch..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <>
            <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-44">
              <option value="">All Statuses</option>
              {['DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_RECEIVED', 'FULLY_RECEIVED', 'CLOSED', 'REJECTED', 'CANCELLED'].map((s) => (
                <option key={s} value={s}>{s.replace(/_/g, ' ')}</option>
              ))}
            </SelectField>
            <label className="flex items-center gap-2 text-xs font-medium px-1 sm:px-2 min-h-[44px] sm:min-h-0 cursor-pointer">
              <input type="checkbox" className="h-4 w-4 shrink-0" checked={overdueOnly} onChange={(e) => setOverdueOnly(e.target.checked)} />
              Overdue only
            </label>
          </>
        }
      />

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-3xl">
          <DialogHeader><DialogTitle>New Draft Purchase Order</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label>Supplier *</Label>
                <SelectField required value={poForm.supplier_id} onChange={(e) => setPoForm({ ...poForm, supplier_id: e.target.value })}>
                  <option value="">Select supplier...</option>
                  {(suppliersPage?.items || []).map((s) => <option key={s.id} value={s.id}>{s.business_name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Expected Delivery Date</Label>
                <Input type="date" value={poForm.expected_delivery_date} onChange={(e) => setPoForm({ ...poForm, expected_delivery_date: e.target.value })} />
              </div>
              <div className="space-y-1">
                <Label>Destination Branch *</Label>
                <SelectField required value={poForm.branch_id} onChange={(e) => setPoForm({ ...poForm, branch_id: e.target.value, warehouse_id: '' })}>
                  <option value="">Select branch...</option>
                  {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Destination Warehouse *</Label>
                <SelectField required value={poForm.warehouse_id} onChange={(e) => setPoForm({ ...poForm, warehouse_id: e.target.value })}>
                  <option value="">Select warehouse...</option>
                  {warehouses.filter((w) => w.branch_id === poForm.branch_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
                </SelectField>
              </div>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <Label>Order Lines *</Label>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => setPoForm((p) => ({ ...p, items: [...p.items, { product_id: '', ordered_qty: '10', unit_cost: '0', discount_pct: '0', tax_rate: '0' }] }))}
                >
                  <Plus className="h-3.5 w-3.5" /> Add Line
                </Button>
              </div>
              {poForm.items.map((it, idx) => (
                <div key={idx} className="grid grid-cols-2 sm:grid-cols-12 gap-2.5 sm:gap-2 items-end border rounded-md p-2.5 bg-secondary/20">
                  <div className="col-span-2 sm:col-span-5 space-y-1">
                    <Label>Product</Label>
                    <SelectField required value={it.product_id} onChange={(e) => handleProductPick(idx, e.target.value)}>
                      <option value="">Select SKU...</option>
                      {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
                    </SelectField>
                  </div>
                  <div className="col-span-1 sm:col-span-2 space-y-1">
                    <Label>Qty</Label>
                    <Input type="number" step="1" min="1" required value={it.ordered_qty} onChange={(e) => {
                      const next = [...poForm.items]; next[idx].ordered_qty = e.target.value; setPoForm({ ...poForm, items: next });
                    }} />
                  </div>
                  <div className="col-span-1 sm:col-span-2 space-y-1">
                    <Label>Unit Cost</Label>
                    <Input type="number" step="0.01" min="0" required value={it.unit_cost} onChange={(e) => {
                      const next = [...poForm.items]; next[idx].unit_cost = e.target.value; setPoForm({ ...poForm, items: next });
                    }} />
                  </div>
                  <div className="col-span-1 sm:col-span-2 space-y-1">
                    <Label>Tax %</Label>
                    <Input type="number" step="0.01" min="0" value={it.tax_rate} onChange={(e) => {
                      const next = [...poForm.items]; next[idx].tax_rate = e.target.value; setPoForm({ ...poForm, items: next });
                    }} />
                  </div>
                  <div className="col-span-1 sm:col-span-1 flex justify-end">
                    {poForm.items.length > 1 && (
                      <Button type="button" size="icon" variant="ghost" aria-label="Remove line" onClick={() => setPoForm((p) => ({ ...p, items: p.items.filter((_, i) => i !== idx) }))}>
                        <Trash2 className="h-4 w-4 text-destructive" />
                      </Button>
                    )}
                  </div>
                </div>
              ))}
            </div>

            <div className="space-y-1"><Label>Notes</Label><Textarea value={poForm.notes} onChange={(e) => setPoForm({ ...poForm, notes: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>{createMutation.isPending ? 'Creating...' : 'Create Draft PO'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function PurchaseOrderDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [modalAction, setModalAction] = useState<'reject' | 'cancel' | 'close' | null>(null);

  const { data: po, isLoading } = useQuery({
    queryKey: ['purchase-order', id],
    queryFn: () => apiRequest<PurchaseOrder>(`/purchase-orders/${id}`),
    enabled: !!id,
  });

  const actionMutation = useMutation({
    mutationFn: ({ action, reason }: { action: string; reason?: string }) =>
      apiRequest<PurchaseOrder>(`/purchase-orders/${id}/${action}`, {
        method: 'POST',
        body: reason !== undefined ? { reason } : {},
      }),
    onSuccess: (updated) => {
      notify('success', `PO ${updated.po_number} updated`, `Status is now ${updated.status}`);
      setModalAction(null);
      void qc.invalidateQueries({ queryKey: ['purchase-order', id] });
      void qc.invalidateQueries({ queryKey: ['purchase-orders'] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
    },
    onError: (err) => notify('error', 'Action blocked', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !po) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground no-print">
        <Link to="/procurement/purchase-orders" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Purchase Orders
        </Link>
      </div>

      <PageHeader
        title={`Purchase Order ${po.po_number}`}
        description={`${po.supplier_name} → ${po.branch_name} (${po.warehouse_name}) · Ordered ${po.order_date}`}
        actions={
          <>
            <StatusBadge status={po.status} />
            <Button variant="outline" size="sm" onClick={() => window.print()}><Printer className="h-4 w-4" /> Print</Button>
            <Button variant="outline" size="sm" onClick={() => void downloadFile(`/purchase-orders/${po.id}/pdf`, `${po.po_number}.pdf`)}>
              <FileDown className="h-4 w-4" /> PDF
            </Button>
            {po.status === 'DRAFT' && (
              <PermissionGate permission="po:submit">
                <Button size="sm" onClick={() => actionMutation.mutate({ action: 'submit' })} disabled={actionMutation.isPending}>
                  <Send className="h-4 w-4" /> Submit for Approval
                </Button>
              </PermissionGate>
            )}
            {po.status === 'SUBMITTED' && (
              <PermissionGate permission="po:approve">
                <Button size="sm" onClick={() => actionMutation.mutate({ action: 'approve' })} disabled={actionMutation.isPending}>
                  <Check className="h-4 w-4" /> Approve PO
                </Button>
                <Button size="sm" variant="destructive" onClick={() => setModalAction('reject')}>
                  <X className="h-4 w-4" /> Reject
                </Button>
              </PermissionGate>
            )}
            {(po.status === 'APPROVED' || po.status === 'PARTIALLY_RECEIVED') && (
              <PermissionGate permission="grn:write">
                <Button size="sm" onClick={() => navigate(`/procurement/grns?create_from_po=${po.id}`)}>
                  <FilePlus2 className="h-4 w-4" /> Receive Goods (GRN)
                </Button>
              </PermissionGate>
            )}
            {(po.status === 'FULLY_RECEIVED' || po.status === 'PARTIALLY_RECEIVED') && (
              <PermissionGate permission="po:cancel">
                <Button size="sm" variant="outline" onClick={() => setModalAction('close')}>Close PO</Button>
              </PermissionGate>
            )}
            {(po.status === 'DRAFT' || po.status === 'SUBMITTED' || po.status === 'APPROVED') && (
              <PermissionGate permission="po:cancel">
                <Button size="sm" variant="ghost" onClick={() => setModalAction('cancel')}>Cancel PO</Button>
              </PermissionGate>
            )}
          </>
        }
      />

      <div className="grid gap-4 md:grid-cols-3 text-sm">
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Supplier &amp; Currency</p>
          <p className="font-semibold">{po.supplier_name}</p>
          <p className="text-xs text-muted-foreground">Currency: {po.currency} · Expected: {po.expected_delivery_date || '—'}</p>
        </Card>
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Receiving Warehouse</p>
          <p className="font-semibold">{po.branch_name}</p>
          <p className="text-xs text-muted-foreground">{po.warehouse_name}</p>
        </Card>
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Authorization</p>
          <p className="text-xs">Created by: <strong>{po.created_by_name}</strong></p>
          <p className="text-xs">Approved by: <strong>{po.approved_by_name || 'Pending'}</strong></p>
        </Card>
      </div>

      {po.status === 'APPROVED' && (
        <div className="rounded-lg border border-primary/20 bg-primary/5 px-4 py-2.5 text-xs dark:border-[#63402D] dark:bg-[#29211C] dark:text-[#E5E0DA]">
          <strong>Accounting Rule:</strong> Approved POs increase <em>Incoming</em> supply projection only. Physical <em>On-Hand</em> stock increases exclusively when a Goods Received Note (GRN) is posted.
        </div>
      )}

      <Card>
        <CardHeader><CardTitle className="text-sm">Line Items &amp; Receipt Progress</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">SKU &amp; Product</th>
                <th className="px-4 py-2.5 text-right">Ordered</th>
                <th className="px-4 py-2.5 text-right">Received (Base)</th>
                <th className="px-4 py-2.5 text-right">Remaining</th>
                <th className="px-4 py-2.5 text-right">Unit Cost</th>
                <th className="px-4 py-2.5 text-right">Line Total</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(po.items || []).map((it) => (
                <tr key={it.id}>
                  <td className="px-4 py-2.5">
                    <p className="font-medium">{it.product_name}</p>
                    <div className="flex items-center gap-1.5 mt-0.5">
                      <span className="text-xs font-mono text-muted-foreground">{it.product_sku}</span>
                      {it.track_batch && <Badge variant="secondary" className="text-[10px]">Batch Req</Badge>}
                      {it.track_expiry && <Badge variant="gold" className="text-[10px]">Expiry Req</Badge>}
                    </div>
                  </td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(it.ordered_qty, 0)} {it.unit_code}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(it.received_base_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-semibold">{formatNumber(it.remaining_base_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(it.unit_cost, po.currency)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-medium">{formatCurrency(it.line_total, po.currency)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="p-4 border-t flex flex-col items-end space-y-1 text-sm">
            <div>Subtotal: <span className="font-mono ml-3">{formatCurrency(po.subtotal, po.currency)}</span></div>
            <div>Discount: <span className="font-mono ml-3">-{formatCurrency(po.discount_total, po.currency)}</span></div>
            <div>Tax: <span className="font-mono ml-3">{formatCurrency(po.tax_total, po.currency)}</span></div>
            <div className="text-base font-semibold pt-1 border-t">Grand Total: <span className="font-mono ml-3">{formatCurrency(po.grand_total, po.currency)}</span></div>
          </div>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={!!modalAction}
        onOpenChange={(o) => !o && setModalAction(null)}
        title={modalAction === 'reject' ? 'Reject Purchase Order' : modalAction === 'cancel' ? 'Cancel Purchase Order' : 'Close Purchase Order'}
        description={
          modalAction === 'close'
            ? 'Closing a partially received PO releases any remaining incoming supply projection.'
            : 'Provide a reason for auditing.'
        }
        confirmLabel={modalAction === 'close' ? 'Close PO' : modalAction === 'reject' ? 'Reject PO' : 'Cancel PO'}
        destructive={modalAction !== 'close'}
        requireReason={modalAction !== 'close'}
        loading={actionMutation.isPending}
        onConfirm={(reason) => modalAction && actionMutation.mutate({ action: modalAction, reason })}
      />
    </div>
  );
}
