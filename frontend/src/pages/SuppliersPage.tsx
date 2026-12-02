import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Plus } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { PageResult, Product, Supplier, SupplierDetails } from '@/types/api';
import { formatCurrency } from '@/lib/utils';
import { CopyableCode, DataTable, KpiCard, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';

export function SuppliersPage() {
  const navigate = useNavigate();
  const { notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState({
    supplier_code: '', business_name: '', contact_person: '', email: '', phone: '',
    address: '', city: '', country: 'USA', tax_id: '', payment_terms: 'NET_30',
    lead_time_days: 7, status: 'ACTIVE', notes: '',
  });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['suppliers', search, status, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (search) qs.set('search', search);
      if (status) qs.set('status', status);
      return apiRequest<PageResult<Supplier>>(`/suppliers?${qs.toString()}`);
    },
  });

  const createMutation = useMutation({
    mutationFn: () => apiRequest<Supplier>('/suppliers', { method: 'POST', body: form }),
    onSuccess: (s) => {
      notify('success', 'Supplier created', s.business_name);
      setModalOpen(false);
      void qc.invalidateQueries({ queryKey: ['suppliers'] });
    },
    onError: (err) => notify('error', 'Failed to create supplier', err instanceof Error ? err.message : 'Error'),
  });

  const columns: ColumnDef<Supplier>[] = [
    { key: 'code', header: 'Code', render: (r) => <CopyableCode value={r.supplier_code} /> },
    {
      key: 'name',
      header: 'Supplier Name',
      render: (r) => (
        <div>
          <p className="font-medium">{r.business_name}</p>
          <p className="text-xs text-muted-foreground">{r.contact_person} · {r.email}</p>
        </div>
      ),
    },
    { key: 'terms', header: 'Terms / Lead', render: (r) => <span className="text-xs">{r.payment_terms} · {r.lead_time_days}d</span> },
    { key: 'val', header: 'Total Procurement', align: 'right', render: (r) => formatCurrency(r.total_procurement_value) },
    { key: 'open', header: 'Open POs', align: 'right', render: (r) => `${r.outstanding_po_count ?? 0} (${formatCurrency(r.outstanding_po_value)})` },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Suppliers & Vendor Directory"
        description="Manage vendor contracts, payment terms, lead times, and procurement spend."
        actions={
          <PermissionGate permission="suppliers:write">
            <Button onClick={() => setModalOpen(true)}><Plus className="h-4 w-4" /> Register Supplier</Button>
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
        onRowClick={(r) => navigate(`/procurement/suppliers/${r.id}`)}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search supplier code, name, contact..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <SelectField value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} className="w-full sm:w-36">
            <option value="">All Statuses</option>
            <option value="ACTIVE">Active</option>
            <option value="INACTIVE">Inactive</option>
            <option value="BLOCKED">Blocked</option>
          </SelectField>
        }
      />

      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="max-w-xl">
          <DialogHeader><DialogTitle>Register New Supplier</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Supplier Code *</Label><Input required value={form.supplier_code} onChange={(e) => setForm({ ...form, supplier_code: e.target.value })} placeholder="SUP-ACME" /></div>
              <div className="space-y-1"><Label>Payment Terms</Label><Input value={form.payment_terms} onChange={(e) => setForm({ ...form, payment_terms: e.target.value })} /></div>
              <div className="space-y-1 sm:col-span-2"><Label>Business Name *</Label><Input required value={form.business_name} onChange={(e) => setForm({ ...form, business_name: e.target.value })} /></div>
              <div className="space-y-1"><Label>Contact Person</Label><Input value={form.contact_person} onChange={(e) => setForm({ ...form, contact_person: e.target.value })} /></div>
              <div className="space-y-1"><Label>Email</Label><Input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
              <div className="space-y-1"><Label>Phone</Label><Input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></div>
              <div className="space-y-1"><Label>Lead Time (days)</Label><Input type="number" min="0" value={form.lead_time_days} onChange={(e) => setForm({ ...form, lead_time_days: Number(e.target.value) })} /></div>
              <div className="space-y-1"><Label>City</Label><Input value={form.city} onChange={(e) => setForm({ ...form, city: e.target.value })} /></div>
              <div className="space-y-1"><Label>Tax ID</Label><Input value={form.tax_id} onChange={(e) => setForm({ ...form, tax_id: e.target.value })} /></div>
            </div>
            <div className="space-y-1"><Label>Notes</Label><Textarea value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} /></div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>{createMutation.isPending ? 'Saving...' : 'Create Supplier'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function SupplierDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkForm, setLinkForm] = useState({ product_id: '', supplier_sku: '', unit_cost: '0', min_order_qty: '1', lead_time_days: 7, is_preferred: true });

  const { data, isLoading } = useQuery({
    queryKey: ['supplier', id],
    queryFn: () => apiRequest<SupplierDetails>(`/suppliers/${id}`),
    enabled: !!id,
  });

  const { data: productsPage } = useQuery({
    queryKey: ['products-select'],
    queryFn: () => apiRequest<PageResult<Product>>('/products?page_size=200&is_active=true'),
    enabled: linkOpen,
  });

  const linkMutation = useMutation({
    mutationFn: () => apiRequest(`/suppliers/${id}/products`, { method: 'POST', body: linkForm }),
    onSuccess: () => {
      notify('success', 'Supplier product catalog updated');
      setLinkOpen(false);
      void qc.invalidateQueries({ queryKey: ['supplier', id] });
    },
    onError: (err) => notify('error', 'Failed to link product', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !data) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;
  const { supplier: s, products, purchase_orders } = data;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground">
        <Link to="/procurement/suppliers" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Suppliers
        </Link>
      </div>

      <PageHeader
        title={s.business_name}
        description={`Code: ${s.supplier_code} · ${s.contact_person || 'No contact'} · ${s.email || '—'} · ${s.city}, ${s.country}`}
        actions={
          <PermissionGate permission="suppliers:write">
            <Button variant="outline" onClick={() => setLinkOpen(true)}><Plus className="h-4 w-4" /> Link Product Pricing</Button>
          </PermissionGate>
        }
      />

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard title="Total Procurement Value" value={formatCurrency(s.total_procurement_value)} highlight />
        <KpiCard title="Outstanding POs" value={`${s.outstanding_po_count ?? 0}`} subtitle={formatCurrency(s.outstanding_po_value)} />
        <KpiCard title="Payment Terms" value={s.payment_terms} />
        <KpiCard title="Default Lead Time" value={`${s.lead_time_days} days`} />
      </div>

      <Card>
        <CardHeader><CardTitle className="text-sm">Supplier Catalog &amp; Agreed Costs</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">SKU</th>
                <th className="px-4 py-2.5 text-left">Product</th>
                <th className="px-4 py-2.5 text-left">Vendor SKU</th>
                <th className="px-4 py-2.5 text-right">Agreed Cost</th>
                <th className="px-4 py-2.5 text-right">MOQ</th>
                <th className="px-4 py-2.5 text-right">Lead Time</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {products.map((sp) => (
                <tr key={sp.id}>
                  <td className="px-4 py-2.5 font-mono text-xs">{sp.product_sku}</td>
                  <td className="px-4 py-2.5 font-medium">{sp.product_name} {sp.is_preferred && <span className="text-[10px] text-gold font-semibold ml-1">★ PREFERRED</span>}</td>
                  <td className="px-4 py-2.5 font-mono text-xs">{sp.supplier_sku || '—'}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(sp.unit_cost)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{sp.min_order_qty}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{sp.lead_time_days}d</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle className="text-sm">Purchase History</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">PO #</th>
                <th className="px-4 py-2.5 text-left">Order Date</th>
                <th className="px-4 py-2.5 text-left">Branch</th>
                <th className="px-4 py-2.5 text-right">Total</th>
                <th className="px-4 py-2.5 text-left">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {purchase_orders.map((po) => (
                <tr key={po.id} onClick={() => navigate(`/procurement/purchase-orders/${po.id}`)} className="cursor-pointer hover:bg-secondary/35">
                  <td className="px-4 py-2.5 font-mono text-xs font-medium">{po.po_number}</td>
                  <td className="px-4 py-2.5">{po.order_date}</td>
                  <td className="px-4 py-2.5">{po.branch_name}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(po.grand_total, po.currency)}</td>
                  <td className="px-4 py-2.5"><StatusBadge status={po.status} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <Dialog open={linkOpen} onOpenChange={setLinkOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Link Product to Supplier</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); linkMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Product *</Label>
              <SelectField required value={linkForm.product_id} onChange={(e) => setLinkForm({ ...linkForm, product_id: e.target.value })}>
                <option value="">Select product...</option>
                {(productsPage?.items || []).map((p) => <option key={p.id} value={p.id}>{p.sku} — {p.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Supplier SKU</Label><Input value={linkForm.supplier_sku} onChange={(e) => setLinkForm({ ...linkForm, supplier_sku: e.target.value })} /></div>
              <div className="space-y-1"><Label>Agreed Unit Cost *</Label><Input type="number" step="0.01" required value={linkForm.unit_cost} onChange={(e) => setLinkForm({ ...linkForm, unit_cost: e.target.value })} /></div>
              <div className="space-y-1"><Label>Min Order Qty</Label><Input type="number" step="1" value={linkForm.min_order_qty} onChange={(e) => setLinkForm({ ...linkForm, min_order_qty: e.target.value })} /></div>
              <div className="space-y-1"><Label>Lead Time (days)</Label><Input type="number" min="0" value={linkForm.lead_time_days} onChange={(e) => setLinkForm({ ...linkForm, lead_time_days: Number(e.target.value) })} /></div>
            </div>
            <label className="flex items-center gap-2 text-xs min-h-[44px] sm:min-h-0 cursor-pointer">
              <input type="checkbox" className="h-4 w-4 shrink-0" checked={linkForm.is_preferred} onChange={(e) => setLinkForm({ ...linkForm, is_preferred: e.target.checked })} />
              Preferred supplier for reorder automation
            </label>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setLinkOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={linkMutation.isPending}>Save Link</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
