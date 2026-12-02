import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BookmarkPlus, PackageMinus } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, InventoryBalance, PageResult, Product, StockReservation, Warehouse } from '@/types/api';
import { formatCurrency, formatNumber, generateIdempotencyKey } from '@/lib/utils';
import { CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField } from '@/components/ui/input';

export function CurrentStockPage() {
  const [searchParams] = useSearchParams();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [tab, setTab] = useState<'balances' | 'reservations'>('balances');
  const [search, setSearch] = useState('');
  const [warehouseId, setWarehouseId] = useState('');
  const [lowStockOnly, setLowStockOnly] = useState(searchParams.get('low_stock') === 'true');
  const [page, setPage] = useState(1);

  const [reserveOpen, setReserveOpen] = useState(false);
  const [issueOpen, setIssueOpen] = useState(false);

  const [resForm, setResForm] = useState({ branch_id: '', warehouse_id: '', product_id: '', quantity: '1', reference_number: '', notes: '' });
  const [issueForm, setIssueForm] = useState({ branch_id: '', warehouse_id: '', product_id: '', quantity: '1', reference_number: '', reason: '' });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: productsPage } = useQuery({ queryKey: ['products-select'], queryFn: () => apiRequest<PageResult<Product>>('/products?page_size=200&is_active=true') });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['inventory-balances', selectedBranchId, warehouseId, search, lowStockOnly, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '25', non_zero: 'true' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (warehouseId) qs.set('warehouse_id', warehouseId);
      if (search) qs.set('search', search);
      if (lowStockOnly) qs.set('low_stock', 'true');
      return apiRequest<PageResult<InventoryBalance>>(`/inventory/balances?${qs.toString()}`);
    },
  });

  const { data: reservations, isLoading: resLoading } = useQuery({
    queryKey: ['reservations', selectedBranchId],
    queryFn: () => {
      const qs = new URLSearchParams({ page_size: '50' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      return apiRequest<PageResult<StockReservation>>(`/reservations?${qs.toString()}`);
    },
    enabled: tab === 'reservations',
  });

  const reserveMutation = useMutation({
    mutationFn: () =>
      apiRequest<StockReservation>('/reservations', {
        method: 'POST',
        body: resForm,
        idempotencyKey: generateIdempotencyKey(),
      }),
    onSuccess: (r) => {
      notify('success', 'Stock reserved', `Reservation ${r.reservation_number} created.`);
      setReserveOpen(false);
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['reservations'] });
    },
    onError: (err) => notify('error', 'Reservation blocked', err instanceof Error ? err.message : 'Insufficient stock'),
  });

  const releaseMutation = useMutation({
    mutationFn: ({ id, fulfill }: { id: string; fulfill: boolean }) =>
      apiRequest(`/reservations/${id}/${fulfill ? 'fulfill' : 'release'}`, { method: 'POST' }),
    onSuccess: () => {
      notify('success', 'Reservation updated');
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['reservations'] });
    },
    onError: (err) => notify('error', 'Operation failed', err instanceof Error ? err.message : 'Error'),
  });

  const issueMutation = useMutation({
    mutationFn: () =>
      apiRequest('/inventory/issue', {
        method: 'POST',
        body: issueForm,
        idempotencyKey: generateIdempotencyKey(),
      }),
    onSuccess: () => {
      notify('success', 'Stock issued', 'Immutable ledger updated using FEFO allocation.');
      setIssueOpen(false);
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
    },
    onError: (err) => notify('error', 'Stock issue blocked', err instanceof Error ? err.message : 'Insufficient or expired stock'),
  });

  const columns: ColumnDef<InventoryBalance>[] = [
    {
      key: 'product',
      header: 'Product & SKU',
      render: (r) => (
        <div>
          <p className="font-medium">{r.product_name}</p>
          <CopyableCode value={r.product_sku} />
        </div>
      ),
    },
    {
      key: 'loc',
      header: 'Branch / Warehouse',
      render: (r) => (
        <div>
          <p className="font-medium text-xs">{r.branch_name}</p>
          <p className="text-xs text-muted-foreground">{r.warehouse_name} {r.batch_number ? `· Lot ${r.batch_number}` : ''}</p>
        </div>
      ),
    },
    { key: 'on_hand', header: 'On-Hand', align: 'right', render: (r) => formatNumber(r.on_hand_qty, 0) },
    { key: 'reserved', header: 'Reserved', align: 'right', render: (r) => formatNumber(r.reserved_qty, 0) },
    {
      key: 'avail',
      header: 'Available',
      align: 'right',
      render: (r) => (
        <span className="font-semibold text-primary dark:text-gold">
          {formatNumber(r.effective_available_qty, 0)}
        </span>
      ),
    },
    { key: 'incoming', header: 'Incoming PO', align: 'right', render: (r) => formatNumber(r.incoming_qty, 0) },
    { key: 'transit', header: 'In-Transit', align: 'right', render: (r) => formatNumber(r.in_transit_qty, 0) },
    {
      key: 'blocked',
      header: 'Quar / Dmg',
      align: 'right',
      render: (r) => `${formatNumber(r.quarantined_qty, 0)} / ${formatNumber(r.damaged_qty, 0)}`,
    },
    { key: 'val', header: 'Value', align: 'right', render: (r) => formatCurrency(r.stock_value) },
  ];

  const resCols: ColumnDef<StockReservation>[] = [
    { key: 'num', header: 'Reservation #', render: (r) => <CopyableCode value={r.reservation_number} /> },
    { key: 'prod', header: 'Product', render: (r) => <div><p className="font-medium">{r.product_name}</p><p className="text-xs font-mono text-muted-foreground">{r.product_sku} {r.batch_number ? `· ${r.batch_number}` : ''}</p></div> },
    { key: 'loc', header: 'Location', render: (r) => `${r.branch_name} / ${r.warehouse_name}` },
    { key: 'qty', header: 'Remaining / Total', align: 'right', render: (r) => `${formatNumber(r.remaining_qty, 0)} / ${formatNumber(r.quantity, 0)}` },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
    {
      key: 'act',
      header: 'Actions',
      align: 'right',
      render: (r) =>
        (r.status === 'ACTIVE' || r.status === 'PARTIALLY_RELEASED') && (
          <PermissionGate permission="inventory:reserve">
            <div className="flex justify-end gap-1.5">
              <Button size="sm" variant="outline" onClick={() => releaseMutation.mutate({ id: r.id, fulfill: false })}>Release</Button>
              <Button size="sm" onClick={() => releaseMutation.mutate({ id: r.id, fulfill: true })}>Fulfill &amp; Issue</Button>
            </div>
          </PermissionGate>
        ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Current Stock & Availability"
        description="Real-time on-hand, reserved, sellable available, incoming PO, in-transit, quarantined, and damaged balances."
        actions={
          <>
            <PermissionGate permission="inventory:reserve">
              <Button variant="outline" onClick={() => setReserveOpen(true)}>
                <BookmarkPlus className="h-4 w-4" /> Reserve Stock
              </Button>
            </PermissionGate>
            <PermissionGate permission="inventory:adjust">
              <Button onClick={() => setIssueOpen(true)}>
                <PackageMinus className="h-4 w-4" /> Issue Stock (FEFO)
              </Button>
            </PermissionGate>
          </>
        }
      />

      <div className="flex flex-wrap gap-2 border-b pb-3">
        <Button variant={tab === 'balances' ? 'default' : 'ghost'} size="sm" onClick={() => setTab('balances')}>Stock Balances</Button>
        <Button variant={tab === 'reservations' ? 'default' : 'ghost'} size="sm" onClick={() => setTab('reservations')}>Stock Reservations</Button>
      </div>

      {tab === 'balances' ? (
        <DataTable
          columns={columns}
          data={data?.items || []}
          loading={isLoading}
          error={error}
          onRetry={() => void refetch()}
          rowKey={(r) => r.id}
          search={search}
          onSearchChange={(v) => { setSearch(v); setPage(1); }}
          searchPlaceholder="Search SKU, product, or batch..."
          page={data?.page}
          totalPages={data?.total_pages}
          total={data?.total}
          onPageChange={setPage}
          filters={
            <>
              <SelectField value={warehouseId} onChange={(e) => { setWarehouseId(e.target.value); setPage(1); }} className="w-full sm:w-48">
                <option value="">All Warehouses</option>
                {warehouses.filter((w) => !selectedBranchId || w.branch_id === selectedBranchId).map((w) => (
                  <option key={w.id} value={w.id}>{w.code} — {w.name}</option>
                ))}
              </SelectField>
              <label className="flex items-center gap-2 text-xs font-medium px-1 sm:px-2 min-h-[44px] sm:min-h-0 cursor-pointer">
                <input type="checkbox" className="h-4 w-4 shrink-0" checked={lowStockOnly} onChange={(e) => setLowStockOnly(e.target.checked)} />
                Low-stock only
              </label>
            </>
          }
        />
      ) : (
        <DataTable
          columns={resCols}
          data={reservations?.items || []}
          loading={resLoading}
          rowKey={(r) => r.id}
        />
      )}

      {/* Reserve Modal */}
      <Dialog open={reserveOpen} onOpenChange={setReserveOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Reserve Available Inventory</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); reserveMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Branch *</Label>
              <SelectField required value={resForm.branch_id} onChange={(e) => setResForm({ ...resForm, branch_id: e.target.value, warehouse_id: '' })}>
                <option value="">Select branch...</option>
                {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
              </SelectField>
            </div>
            <div className="space-y-1">
              <Label>Warehouse *</Label>
              <SelectField required value={resForm.warehouse_id} onChange={(e) => setResForm({ ...resForm, warehouse_id: e.target.value })}>
                <option value="">Select warehouse...</option>
                {warehouses.filter((w) => w.branch_id === resForm.branch_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </SelectField>
            </div>
            <div className="space-y-1">
              <Label>Product *</Label>
              <SelectField required value={resForm.product_id} onChange={(e) => setResForm({ ...resForm, product_id: e.target.value })}>
                <option value="">Select product...</option>
                {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Quantity *</Label><Input type="number" step="0.01" min="0.01" required value={resForm.quantity} onChange={(e) => setResForm({ ...resForm, quantity: e.target.value })} /></div>
              <div className="space-y-1"><Label>Reference #</Label><Input value={resForm.reference_number} onChange={(e) => setResForm({ ...resForm, reference_number: e.target.value })} placeholder="SO-1001" /></div>
            </div>
            <div className="space-y-1"><Label>Notes</Label><Input value={resForm.notes} onChange={(e) => setResForm({ ...resForm, notes: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setReserveOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={reserveMutation.isPending}>{reserveMutation.isPending ? 'Reserving...' : 'Confirm Reservation'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      {/* Issue Stock Modal */}
      <Dialog open={issueOpen} onOpenChange={setIssueOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Issue Stock (FEFO Enforced)</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); issueMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Branch *</Label>
              <SelectField required value={issueForm.branch_id} onChange={(e) => setIssueForm({ ...issueForm, branch_id: e.target.value, warehouse_id: '' })}>
                <option value="">Select branch...</option>
                {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
              </SelectField>
            </div>
            <div className="space-y-1">
              <Label>Warehouse *</Label>
              <SelectField required value={issueForm.warehouse_id} onChange={(e) => setIssueForm({ ...issueForm, warehouse_id: e.target.value })}>
                <option value="">Select warehouse...</option>
                {warehouses.filter((w) => w.branch_id === issueForm.branch_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </SelectField>
            </div>
            <div className="space-y-1">
              <Label>Product *</Label>
              <SelectField required value={issueForm.product_id} onChange={(e) => setIssueForm({ ...issueForm, product_id: e.target.value })}>
                <option value="">Select product...</option>
                {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Quantity *</Label><Input type="number" step="0.01" min="0.01" required value={issueForm.quantity} onChange={(e) => setIssueForm({ ...issueForm, quantity: e.target.value })} /></div>
              <div className="space-y-1"><Label>Order / Reference #</Label><Input value={issueForm.reference_number} onChange={(e) => setIssueForm({ ...issueForm, reference_number: e.target.value })} placeholder="SO-2026-..." /></div>
            </div>
            <div className="space-y-1"><Label>Reason *</Label><Input required value={issueForm.reason} onChange={(e) => setIssueForm({ ...issueForm, reason: e.target.value })} placeholder="Customer dispatch / production issue" /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setIssueOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={issueMutation.isPending}>{issueMutation.isPending ? 'Issuing...' : 'Issue Stock'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
