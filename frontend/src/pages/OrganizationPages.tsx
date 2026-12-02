import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Building2, MapPin, Plus, Warehouse as WarehouseIcon } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { Branch, BranchOverview, StorageLocation, Warehouse } from '@/types/api';
import { formatCurrency, formatNumber } from '@/lib/utils';
import { CopyableCode, KpiCard, PageHeader, PermissionGate, StatusBadge } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField } from '@/components/ui/input';

export function BranchesPage() {
  const navigate = useNavigate();
  const { notify } = useApp();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState({ code: '', name: '', city: '', state: '', country: 'USA', manager_name: '', email: '', phone: '' });

  const { data: branches = [], isLoading } = useQuery({
    queryKey: ['branches', 'all'],
    queryFn: () => apiRequest<Branch[]>('/branches?include_inactive=true'),
  });

  const createMutation = useMutation({
    mutationFn: () => apiRequest<Branch>('/branches', { method: 'POST', body: form }),
    onSuccess: (b) => {
      notify('success', 'Branch created', b.name);
      setOpen(false);
      void qc.invalidateQueries({ queryKey: ['branches'] });
    },
    onError: (err) => notify('error', 'Failed to create branch', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Branches & Regional Hubs"
        description="Manage authorized operating branches, inventory settings, and regional hub status."
        actions={
          <PermissionGate permission="branches:write">
            <Button onClick={() => setOpen(true)}><Plus className="h-4 w-4" /> New Branch</Button>
          </PermissionGate>
        }
      />

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 3 }).map((_, i) => <div key={i} className="h-36 rounded-lg border bg-card animate-pulse" />)}
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {branches.map((b) => (
            <Card key={b.id} onClick={() => navigate(`/organization/branches/${b.id}`)} className="cursor-pointer hover:shadow-elevated transition-shadow">
              <CardHeader className="pb-2">
                <div className="flex items-center justify-between">
                  <CopyableCode value={b.code} />
                  <StatusBadge status={b.is_active ? 'ACTIVE' : 'INACTIVE'} />
                </div>
                <CardTitle className="pt-2 flex items-center gap-2"><Building2 className="h-4 w-4 text-gold" /> {b.name}</CardTitle>
              </CardHeader>
              <CardContent className="text-xs text-muted-foreground space-y-1">
                <p>{b.city}, {b.state} {b.country}</p>
                <p>Manager: {b.manager_name || '—'}</p>
                <p>{b.email}</p>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Create Branch</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Code *</Label><Input required value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} placeholder="BR-MIA" /></div>
              <div className="space-y-1"><Label>Manager Name</Label><Input value={form.manager_name} onChange={(e) => setForm({ ...form, manager_name: e.target.value })} /></div>
              <div className="space-y-1 sm:col-span-2"><Label>Branch Name *</Label><Input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></div>
              <div className="space-y-1"><Label>City</Label><Input value={form.city} onChange={(e) => setForm({ ...form, city: e.target.value })} /></div>
              <div className="space-y-1"><Label>State</Label><Input value={form.state} onChange={(e) => setForm({ ...form, state: e.target.value })} /></div>
              <div className="space-y-1"><Label>Email</Label><Input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
              <div className="space-y-1"><Label>Phone</Label><Input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></div>
            </div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>Create Branch</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function BranchDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();

  const { data: ov, isLoading } = useQuery({
    queryKey: ['branch-overview', id],
    queryFn: () => apiRequest<BranchOverview>(`/branches/${id}`),
    enabled: !!id,
  });

  const { data: warehouses = [] } = useQuery({
    queryKey: ['branch-warehouses', id],
    queryFn: () => apiRequest<Warehouse[]>(`/warehouses?branch_id=${id}`),
    enabled: !!id,
  });

  const toggleMutation = useMutation({
    mutationFn: () => {
      if (!ov) throw new Error('missing branch');
      return apiRequest<Branch>(`/branches/${id}`, {
        method: 'PUT',
        body: { ...ov.branch, is_active: !ov.branch.is_active },
      });
    },
    onSuccess: (b) => {
      notify('success', b.is_active ? 'Branch activated' : 'Branch deactivated');
      void qc.invalidateQueries({ queryKey: ['branch-overview', id] });
      void qc.invalidateQueries({ queryKey: ['branches'] });
    },
    onError: (err) => notify('error', 'Update failed', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !ov) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <div className="text-xs text-muted-foreground">
        <Link to="/organization/branches" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Branches
        </Link>
      </div>
      <PageHeader
        title={ov.branch.name}
        description={`Code: ${ov.branch.code} · ${ov.branch.city}, ${ov.branch.state} · Manager: ${ov.branch.manager_name || '—'}`}
        actions={
          <>
            <StatusBadge status={ov.branch.is_active ? 'ACTIVE' : 'INACTIVE'} />
            <PermissionGate permission="branches:write">
              <Button variant="outline" size="sm" onClick={() => toggleMutation.mutate()}>
                {ov.branch.is_active ? 'Deactivate Branch' : 'Activate Branch'}
              </Button>
            </PermissionGate>
          </>
        }
      />

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard title="Stock Valuation" value={formatCurrency(ov.stock_value)} subtitle={`${ov.sku_count} active SKUs`} highlight />
        <KpiCard title="On-Hand / Available" value={`${formatNumber(ov.total_on_hand_units, 0)} / ${formatNumber(ov.total_available_units, 0)}`} />
        <KpiCard title="Incoming / In-Transit" value={`${formatNumber(ov.incoming_units, 0)} / ${formatNumber(ov.in_transit_in_units, 0)}`} subtitle={`${ov.outgoing_transfers} outgoing transfers`} />
        <KpiCard title="Low-Stock Products" value={ov.low_stock_products} tone={ov.low_stock_products > 0 ? 'warning' : 'default'} />
      </div>

      <Card>
        <CardHeader><CardTitle className="text-sm">Branch Warehouses ({ov.warehouse_count})</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">Code</th>
                <th className="px-4 py-2.5 text-left">Name</th>
                <th className="px-4 py-2.5 text-left">Type</th>
                <th className="px-4 py-2.5 text-left">Default</th>
                <th className="px-4 py-2.5 text-left">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {warehouses.map((w) => (
                <tr key={w.id}>
                  <td className="px-4 py-2.5 font-mono text-xs">{w.code}</td>
                  <td className="px-4 py-2.5 font-medium">{w.name}</td>
                  <td className="px-4 py-2.5 text-xs">{w.warehouse_type}</td>
                  <td className="px-4 py-2.5 text-xs">{w.is_default ? '★ Default' : '—'}</td>
                  <td className="px-4 py-2.5"><StatusBadge status={w.is_active ? 'ACTIVE' : 'INACTIVE'} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  );
}

export function WarehousesPage() {
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState({ branch_id: '', code: '', name: '', warehouse_type: 'MAIN', address: '', is_default: false });

  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });
  const { data: warehouses = [], isLoading } = useQuery({
    queryKey: ['warehouses', selectedBranchId],
    queryFn: () => apiRequest<Warehouse[]>(selectedBranchId ? `/warehouses?branch_id=${selectedBranchId}` : '/warehouses'),
  });

  const createMutation = useMutation({
    mutationFn: () => apiRequest<Warehouse>('/warehouses', { method: 'POST', body: form }),
    onSuccess: (w) => {
      notify('success', 'Warehouse created', w.name);
      setOpen(false);
      void qc.invalidateQueries({ queryKey: ['warehouses'] });
    },
    onError: (err) => notify('error', 'Failed to create warehouse', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Warehouses"
        description="Configure main, cold-chain, retail, and quarantine warehouses within each branch."
        actions={
          <PermissionGate permission="warehouses:write">
            <Button onClick={() => setOpen(true)}><Plus className="h-4 w-4" /> Add Warehouse</Button>
          </PermissionGate>
        }
      />

      <Card>
        <CardContent className="p-0 overflow-x-auto">
          {isLoading ? (
            <div className="p-6 h-40 animate-pulse bg-muted/30" />
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b bg-secondary/40 text-xs uppercase text-muted-foreground">
                  <th className="px-4 py-3 text-left">Code</th>
                  <th className="px-4 py-3 text-left">Warehouse Name</th>
                  <th className="px-4 py-3 text-left">Branch</th>
                  <th className="px-4 py-3 text-left">Type</th>
                  <th className="px-4 py-3 text-left">Default</th>
                  <th className="px-4 py-3 text-left">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {warehouses.map((w) => (
                  <tr key={w.id}>
                    <td className="px-4 py-3"><CopyableCode value={w.code} /></td>
                    <td className="px-4 py-3 font-medium">
                      <div className="flex items-center gap-2 whitespace-nowrap"><WarehouseIcon className="h-4 w-4 text-gold shrink-0" /> {w.name}</div>
                    </td>
                    <td className="px-4 py-3 text-xs">{w.branch_name}</td>
                    <td className="px-4 py-3 text-xs">{w.warehouse_type}</td>
                    <td className="px-4 py-3 text-xs">{w.is_default ? '★ Default' : '—'}</td>
                    <td className="px-4 py-3"><StatusBadge status={w.is_active ? 'ACTIVE' : 'INACTIVE'} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Create Warehouse</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Branch *</Label>
              <SelectField required value={form.branch_id} onChange={(e) => setForm({ ...form, branch_id: e.target.value })}>
                <option value="">Select branch...</option>
                {branches.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Code *</Label><Input required value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} placeholder="WH-02" /></div>
              <div className="space-y-1">
                <Label>Type *</Label>
                <SelectField value={form.warehouse_type} onChange={(e) => setForm({ ...form, warehouse_type: e.target.value })}>
                  <option value="MAIN">MAIN</option>
                  <option value="COLD_STORAGE">COLD_STORAGE</option>
                  <option value="RETAIL">RETAIL</option>
                  <option value="QUARANTINE">QUARANTINE</option>
                  <option value="GENERAL">GENERAL</option>
                </SelectField>
              </div>
            </div>
            <div className="space-y-1"><Label>Name *</Label><Input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></div>
            <label className="flex items-center gap-2 text-xs min-h-[44px] sm:min-h-0 cursor-pointer">
              <input type="checkbox" className="h-4 w-4 shrink-0" checked={form.is_default} onChange={(e) => setForm({ ...form, is_default: e.target.checked })} />
              Set as default receiving warehouse for branch
            </label>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>Create Warehouse</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function StorageLocationsPage() {
  const { notify } = useApp();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState({ warehouse_id: '', code: '', name: '', aisle: '', rack: '', bin: '', location_type: 'STORAGE' });

  const { data: warehouses = [] } = useQuery({ queryKey: ['warehouses'], queryFn: () => apiRequest<Warehouse[]>('/warehouses') });
  const { data: locations = [], isLoading } = useQuery({ queryKey: ['storage-locations'], queryFn: () => apiRequest<StorageLocation[]>('/storage-locations') });

  const createMutation = useMutation({
    mutationFn: () => apiRequest<StorageLocation>('/storage-locations', { method: 'POST', body: form }),
    onSuccess: (l) => {
      notify('success', 'Storage location created', l.code);
      setOpen(false);
      void qc.invalidateQueries({ queryKey: ['storage-locations'] });
    },
    onError: (err) => notify('error', 'Failed to create location', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Storage Locations & Bins"
        description="Manage aisle, rack, bin, receiving dock, and quarantine storage locations."
        actions={
          <PermissionGate permission="warehouses:write">
            <Button onClick={() => setOpen(true)}><Plus className="h-4 w-4" /> Add Location</Button>
          </PermissionGate>
        }
      />

      <Card>
        <CardContent className="p-0 overflow-x-auto">
          {isLoading ? (
            <div className="p-6 h-40 animate-pulse bg-muted/30" />
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b bg-secondary/40 text-xs uppercase text-muted-foreground">
                  <th className="px-4 py-3 text-left">Bin Code</th>
                  <th className="px-4 py-3 text-left">Name</th>
                  <th className="px-4 py-3 text-left">Warehouse / Branch</th>
                  <th className="px-4 py-3 text-left">Aisle / Rack / Bin</th>
                  <th className="px-4 py-3 text-left">Type</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {locations.map((l) => (
                  <tr key={l.id}>
                    <td className="px-4 py-3 font-mono text-xs font-medium"><MapPin className="inline h-3.5 w-3.5 mr-1 text-gold" />{l.code}</td>
                    <td className="px-4 py-3 font-medium">{l.name}</td>
                    <td className="px-4 py-3 text-xs">{l.warehouse_name} ({l.branch_name})</td>
                    <td className="px-4 py-3 font-mono text-xs">{[l.aisle, l.rack, l.bin].filter(Boolean).join(' / ') || '—'}</td>
                    <td className="px-4 py-3 text-xs">{l.location_type}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Add Storage Location</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); createMutation.mutate(); }} className="space-y-3">
            <div className="space-y-1">
              <Label>Warehouse *</Label>
              <SelectField required value={form.warehouse_id} onChange={(e) => setForm({ ...form, warehouse_id: e.target.value })}>
                <option value="">Select warehouse...</option>
                {warehouses.map((w) => <option key={w.id} value={w.id}>{w.branch_name} — {w.name}</option>)}
              </SelectField>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Code *</Label><Input required value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} placeholder="A2-R1-B3" /></div>
              <div className="space-y-1">
                <Label>Type *</Label>
                <SelectField value={form.location_type} onChange={(e) => setForm({ ...form, location_type: e.target.value })}>
                  <option value="STORAGE">STORAGE</option>
                  <option value="RECEIVING">RECEIVING</option>
                  <option value="DISPATCH">DISPATCH</option>
                  <option value="QUARANTINE">QUARANTINE</option>
                  <option value="DAMAGED">DAMAGED</option>
                </SelectField>
              </div>
              <div className="space-y-1 sm:col-span-2"><Label>Name *</Label><Input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></div>
              <div className="space-y-1"><Label>Aisle</Label><Input value={form.aisle} onChange={(e) => setForm({ ...form, aisle: e.target.value })} /></div>
              <div className="space-y-1"><Label>Rack / Bin</Label><Input value={form.rack} onChange={(e) => setForm({ ...form, rack: e.target.value })} /></div>
            </div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={createMutation.isPending}>Save Location</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
