import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CheckCircle2, FileDown, Plus, Printer } from 'lucide-react';
import { apiRequest, downloadFile } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { GoodsReceivedNote, PageResult, PurchaseOrder } from '@/types/api';
import { formatCurrency, formatDateTime, formatNumber, generateIdempotencyKey } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

interface DraftGRNLine {
  po_item_id: string;
  sku: string;
  name: string;
  remaining: number;
  track_batch: boolean;
  track_expiry: boolean;
  accepted_qty: string;
  rejected_qty: string;
  batch_number: string;
  manufacturing_date: string;
  expiry_date: string;
  unit_cost: string;
  rejection_reason: string;
}

export function GRNsPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState(searchParams.get('search') || '');
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [createOpen, setCreateOpen] = useState(false);

  const [selectedPOId, setSelectedPOId] = useState(searchParams.get('create_from_po') || '');
  const [deliveryRef, setDeliveryRef] = useState('');
  const [notes, setNotes] = useState('');
  const [lines, setLines] = useState<DraftGRNLine[]>([]);

  useEffect(() => {
    if (searchParams.get('create_from_po')) {
      setSelectedPOId(searchParams.get('create_from_po') || '');
      setCreateOpen(true);
    }
  }, [searchParams]);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['grns', selectedBranchId, search, status, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      return apiRequest<PageResult<GoodsReceivedNote>>(`/grns?${qs.toString()}`);
    },
  });

  const { data: openPOs } = useQuery({
    queryKey: ['open-pos-for-grn'],
    queryFn: async () => {
      const [app, part] = await Promise.all([
        apiRequest<PageResult<PurchaseOrder>>('/purchase-orders?status=APPROVED&page_size=100'),
        apiRequest<PageResult<PurchaseOrder>>('/purchase-orders?status=PARTIALLY_RECEIVED&page_size=100'),
      ]);
      return [...app.items, ...part.items];
    },
    enabled: createOpen,
  });

  const { data: selectedPODetail } = useQuery({
    queryKey: ['po-detail-for-grn', selectedPOId],
    queryFn: () => apiRequest<PurchaseOrder>(`/purchase-orders/${selectedPOId}`),
    enabled: createOpen && !!selectedPOId,
  });

  useEffect(() => {
    if (selectedPODetail?.items) {
      setLines(
        selectedPODetail.items
          .filter((it) => Number(it.remaining_base_qty) > 0)
          .map((it) => ({
            po_item_id: it.id,
            sku: it.product_sku,
            name: it.product_name,
            remaining: Number(it.remaining_base_qty),
            track_batch: it.track_batch,
            track_expiry: it.track_expiry,
            accepted_qty: it.remaining_base_qty,
            rejected_qty: '0',
            batch_number: it.track_batch ? `LOT-${Date.now().toString().slice(-5)}` : '',
            manufacturing_date: '',
            expiry_date: '',
            unit_cost: (Number(it.unit_cost) / Number(it.conversion_factor || 1)).toFixed(4),
            rejection_reason: '',
          })),
      );
    }
  }, [selectedPODetail]);

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<GoodsReceivedNote>('/grns', {
        method: 'POST',
        body: {
          purchase_order_id: selectedPOId,
          supplier_delivery_ref: deliveryRef,
          inspection_notes: notes,
          items: lines
            .filter((l) => Number(l.accepted_qty) + Number(l.rejected_qty) > 0)
            .map((l) => ({
              po_item_id: l.po_item_id,
              accepted_qty: l.accepted_qty || '0',
              rejected_qty: l.rejected_qty || '0',
              batch_number: l.batch_number,
              manufacturing_date: l.manufacturing_date || null,
              expiry_date: l.expiry_date || null,
              unit_cost: l.unit_cost,
              rejection_reason: l.rejection_reason,
            })),
        },
      }),
    onSuccess: (g) => {
      notify('success', 'Draft GRN created', `${g.grn_number} ready for inspection and posting.`);
      setCreateOpen(false);
      void qc.invalidateQueries({ queryKey: ['grns'] });
      navigate(`/procurement/grns/${g.id}`);
    },
    onError: (err) => notify('error', 'Failed to create GRN', err instanceof Error ? err.message : 'Validation failed'),
  });

  const columns: ColumnDef<GoodsReceivedNote>[] = [
    { key: 'num', header: 'GRN #', render: (r) => <CopyableCode value={r.grn_number} /> },
    { key: 'po', header: 'PO Reference', render: (r) => <span className="font-mono text-xs">{r.po_number}</span> },
    { key: 'sup', header: 'Supplier', render: (r) => <span className="font-medium">{r.supplier_name}</span> },
    { key: 'loc', header: 'Receiving Warehouse', render: (r) => <span className="text-xs">{r.branch_name} · {r.warehouse_name}</span> },
    { key: 'date', header: 'Received Date', render: (r) => r.received_date },
    { key: 'ref', header: 'Delivery Ref', render: (r) => <span className="font-mono text-xs">{r.supplier_delivery_ref || '—'}</span> },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Goods Received Notes (GRN)"
        description="Inspect inbound PO deliveries, capture batch/expiry lots, isolate damaged rejects, and atomically post to the stock ledger."
        actions={
          <PermissionGate permission="grn:write">
            <Button onClick={() => setCreateOpen(true)}><Plus className="h-4 w-4" /> Receive Against PO</Button>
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
        onRowClick={(r) => navigate(`/procurement/grns/${r.id}`)}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search GRN #, PO #, supplier, delivery ref..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-36">
            <option value="">All Statuses</option>
            <option value="DRAFT">Draft</option>
            <option value="POSTED">Posted</option>
          </SelectField>
        }
      />

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-4xl">
          <DialogHeader><DialogTitle>Create Goods Received Note (GRN)</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label>Approved Purchase Order *</Label>
                <SelectField required value={selectedPOId} onChange={(e) => setSelectedPOId(e.target.value)}>
                  <option value="">Select PO...</option>
                  {(openPOs || []).map((po) => <option key={po.id} value={po.id}>{po.po_number} — {po.supplier_name} ({po.branch_name})</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Supplier Delivery Note / Waybill Ref</Label>
                <Input value={deliveryRef} onChange={(e) => setDeliveryRef(e.target.value)} placeholder="DN-88412" />
              </div>
            </div>

            {lines.length > 0 && (
              <div className="space-y-2 max-h-80 overflow-y-auto pr-1">
                {lines.map((l, idx) => (
                  <div key={l.po_item_id} className="rounded-md border p-3 bg-secondary/20 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-1 text-xs">
                      <span className="font-semibold">{l.sku} — {l.name}</span>
                      <span className="text-muted-foreground">Open PO Remaining: <strong>{l.remaining}</strong></span>
                    </div>
                    <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
                      <div>
                        <Label>Accepted *</Label>
                        <Input type="number" step="0.01" min="0" value={l.accepted_qty} onChange={(e) => {
                          const next = [...lines]; next[idx].accepted_qty = e.target.value; setLines(next);
                        }} />
                      </div>
                      <div>
                        <Label>Rejected</Label>
                        <Input type="number" step="0.01" min="0" value={l.rejected_qty} onChange={(e) => {
                          const next = [...lines]; next[idx].rejected_qty = e.target.value; setLines(next);
                        }} />
                      </div>
                      <div className="col-span-2 sm:col-span-1">
                        <Label>Batch #{l.track_batch ? ' *' : ''}</Label>
                        <Input required={l.track_batch} value={l.batch_number} onChange={(e) => {
                          const next = [...lines]; next[idx].batch_number = e.target.value; setLines(next);
                        }} />
                      </div>
                      <div className="col-span-2 sm:col-span-1">
                        <Label>Mfg Date</Label>
                        <Input type="date" value={l.manufacturing_date} onChange={(e) => {
                          const next = [...lines]; next[idx].manufacturing_date = e.target.value; setLines(next);
                        }} />
                      </div>
                      <div className="col-span-2 sm:col-span-1">
                        <Label>Expiry Date{l.track_expiry ? ' *' : ''}</Label>
                        <Input type="date" required={l.track_expiry} value={l.expiry_date} onChange={(e) => {
                          const next = [...lines]; next[idx].expiry_date = e.target.value; setLines(next);
                        }} />
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}

            <div className="space-y-1"><Label>Inspection Notes</Label><Textarea value={notes} onChange={(e) => setNotes(e.target.value)} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={!selectedPOId || lines.length === 0 || createMutation.isPending}>
                {createMutation.isPending ? 'Creating Draft...' : 'Save Draft GRN'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function GRNDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [postOpen, setPostOpen] = useState(false);

  const { data: grn, isLoading } = useQuery({
    queryKey: ['grn', id],
    queryFn: () => apiRequest<GoodsReceivedNote>(`/grns/${id}`),
    enabled: !!id,
  });

  const postMutation = useMutation({
    mutationFn: () =>
      apiRequest<GoodsReceivedNote>(`/grns/${id}/post`, {
        method: 'POST',
        idempotencyKey: generateIdempotencyKey(),
      }),
    onSuccess: (updated) => {
      notify('success', `GRN ${updated.grn_number} posted`, 'Inventory batches, balances, PO status, and stock ledger updated atomically.');
      setPostOpen(false);
      void qc.invalidateQueries({ queryKey: ['grn', id] });
      void qc.invalidateQueries({ queryKey: ['grns'] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
      void qc.invalidateQueries({ queryKey: ['batches'] });
    },
    onError: (err) => notify('error', 'GRN posting blocked', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !grn) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground no-print">
        <Link to="/procurement/grns" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to GRNs
        </Link>
      </div>

      <PageHeader
        title={`GRN ${grn.grn_number}`}
        description={`PO ${grn.po_number} · ${grn.supplier_name} → ${grn.branch_name} (${grn.warehouse_name})`}
        actions={
          <>
            <StatusBadge status={grn.status} />
            <Button variant="outline" size="sm" onClick={() => window.print()}><Printer className="h-4 w-4" /> Print</Button>
            <Button variant="outline" size="sm" onClick={() => void downloadFile(`/grns/${grn.id}/pdf`, `${grn.grn_number}.pdf`)}>
              <FileDown className="h-4 w-4" /> PDF
            </Button>
            {grn.status === 'DRAFT' && (
              <PermissionGate permission="grn:post">
                <Button size="sm" onClick={() => setPostOpen(true)}>
                  <CheckCircle2 className="h-4 w-4" /> Confirm &amp; Post Receipt
                </Button>
              </PermissionGate>
            )}
          </>
        }
      />

      <div className="grid gap-4 md:grid-cols-3 text-sm">
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Originating PO</p>
          <p className="font-mono font-semibold"><Link to={`/procurement/purchase-orders/${grn.purchase_order_id}`} className="underline">{grn.po_number}</Link></p>
          <p className="text-xs text-muted-foreground">Delivery Ref: {grn.supplier_delivery_ref || '—'}</p>
        </Card>
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Inspection &amp; Date</p>
          <p className="font-semibold">Received {grn.received_date}</p>
          <p className="text-xs text-muted-foreground">{grn.inspection_notes || 'No inspection remarks'}</p>
        </Card>
        <Card className="p-4 space-y-1">
          <p className="text-xs text-muted-foreground uppercase">Ledger Posting</p>
          <p className="text-xs">Posted by: <strong>{grn.posted_by_name || 'Pending'}</strong></p>
          <p className="text-xs text-muted-foreground">{grn.posted_at ? formatDateTime(grn.posted_at) : 'Not posted yet'}</p>
        </Card>
      </div>

      <Card>
        <CardHeader><CardTitle className="text-sm">Received Items, Batches &amp; Rejections</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">SKU &amp; Product</th>
                <th className="px-4 py-2.5 text-left">Batch #</th>
                <th className="px-4 py-2.5 text-left">Expiry</th>
                <th className="px-4 py-2.5 text-right">Accepted</th>
                <th className="px-4 py-2.5 text-right">Rejected</th>
                <th className="px-4 py-2.5 text-right">Unit Cost</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(grn.items || []).map((it) => (
                <tr key={it.id}>
                  <td className="px-4 py-2.5"><p className="font-medium">{it.product_name}</p><p className="text-xs font-mono text-muted-foreground">{it.product_sku}</p></td>
                  <td className="px-4 py-2.5 font-mono text-xs">{it.batch_number || '—'}</td>
                  <td className="px-4 py-2.5 font-mono text-xs">{it.expiry_date || '—'}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums text-emerald-700 dark:text-[#91A58D] font-semibold">{formatNumber(it.accepted_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums text-destructive">{formatNumber(it.rejected_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(it.unit_cost)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={postOpen}
        onOpenChange={setPostOpen}
        title={`Post GRN ${grn.grn_number}`}
        description="Posting executes in a single database transaction: creates batches, credits sellable ON_HAND stock for accepted quantities, records DAMAGED rejections separately, reduces PO incoming, and writes immutable ledger entries."
        confirmLabel="Post Receipt Atomically"
        loading={postMutation.isPending}
        onConfirm={() => postMutation.mutate()}
      />
    </div>
  );
}
