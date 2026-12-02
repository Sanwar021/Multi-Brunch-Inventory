import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Shield, UserCheck, UserX } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { AuditLog, Branch, Organization, PageResult, Permission, Role, User } from '@/types/api';
import { formatDateTime } from '@/lib/utils';
import { CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField } from '@/components/ui/input';

export function UsersPage() {
  const { notify } = useApp();
  const qc = useQueryClient();
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<User | null>(null);

  const [form, setForm] = useState({
    email: '', password: '', full_name: '', phone: '', job_title: '',
    all_branches_access: false, role_ids: [] as string[], branch_ids: [] as string[],
  });

  const { data: roles = [] } = useQuery({ queryKey: ['roles'], queryFn: () => apiRequest<Role[]>('/roles') });
  const { data: branches = [] } = useQuery({ queryKey: ['branches'], queryFn: () => apiRequest<Branch[]>('/branches') });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['users', page, search],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (search) qs.set('search', search);
      return apiRequest<PageResult<User>>(`/users?${qs.toString()}`);
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm({ email: '', password: '', full_name: '', phone: '', job_title: '', all_branches_access: false, role_ids: [], branch_ids: [] });
    setModalOpen(true);
  };

  const openEdit = (u: User) => {
    setEditing(u);
    setForm({
      email: u.email,
      password: '',
      full_name: u.full_name,
      phone: u.phone,
      job_title: u.job_title,
      all_branches_access: u.all_branches_access,
      role_ids: u.roles.map((r) => r.id),
      branch_ids: u.branch_ids || [],
    });
    setModalOpen(true);
  };

  const saveMutation = useMutation({
    mutationFn: () => {
      if (editing) {
        return apiRequest<User>(`/users/${editing.id}`, {
          method: 'PUT',
          body: {
            full_name: form.full_name,
            phone: form.phone,
            job_title: form.job_title,
            all_branches_access: form.all_branches_access,
            is_active: editing.is_active,
            role_ids: form.role_ids,
            branch_ids: form.branch_ids,
            reset_password: form.password || undefined,
          },
        });
      }
      return apiRequest<User>('/users', { method: 'POST', body: form });
    },
    onSuccess: (u) => {
      notify('success', editing ? 'User updated' : 'User created', u.email);
      setModalOpen(false);
      void qc.invalidateQueries({ queryKey: ['users'] });
    },
    onError: (err) => notify('error', 'Failed to save user', err instanceof Error ? err.message : 'Error'),
  });

  const toggleActiveMutation = useMutation({
    mutationFn: (u: User) => apiRequest<User>(`/users/${u.id}/${u.is_active ? 'deactivate' : 'activate'}`, { method: 'POST' }),
    onSuccess: (u) => {
      notify('success', u.is_active ? 'User activated' : 'User deactivated', u.email);
      void qc.invalidateQueries({ queryKey: ['users'] });
    },
    onError: (err) => notify('error', 'Update failed', err instanceof Error ? err.message : 'Error'),
  });

  const toggleId = (list: string[], id: string) =>
    list.includes(id) ? list.filter((x) => x !== id) : [...list, id];

  const columns: ColumnDef<User>[] = [
    {
      key: 'user',
      header: 'User',
      render: (r) => (
        <div>
          <p className="font-medium">{r.full_name}</p>
          <p className="text-xs text-muted-foreground">{r.email} {r.job_title ? `· ${r.job_title}` : ''}</p>
        </div>
      ),
    },
    {
      key: 'roles',
      header: 'Roles',
      render: (r) => <div className="flex flex-wrap gap-1">{r.roles.map((rl) => <Badge key={rl.id} variant="secondary">{rl.name}</Badge>)}</div>,
    },
    {
      key: 'scope',
      header: 'Branch Isolation Scope',
      render: (r) =>
        r.all_branches_access ? (
          <Badge variant="gold">All Organization Branches</Badge>
        ) : (
          <span className="text-xs text-muted-foreground">{r.branch_ids.length} assigned branch(es)</span>
        ),
    },
    { key: 'status', header: 'Status', render: (r) => <StatusBadge status={r.is_active ? 'ACTIVE' : 'INACTIVE'} /> },
    {
      key: 'act',
      header: 'Actions',
      align: 'right',
      render: (r) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" variant="ghost" onClick={() => openEdit(r)}>Edit</Button>
          <Button size="sm" variant="outline" className="min-w-[44px] sm:min-w-0" onClick={() => toggleActiveMutation.mutate(r)} title={r.is_active ? 'Deactivate' : 'Activate'} aria-label={r.is_active ? 'Deactivate user' : 'Activate user'}>
            {r.is_active ? <UserX className="h-3.5 w-3.5 text-destructive" /> : <UserCheck className="h-3.5 w-3.5 text-emerald-600" />}
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="User Management & Branch Isolation"
        description="Assign roles, manage active status, and restrict users to specific operating branches."
        actions={<Button onClick={openCreate}><Plus className="h-4 w-4" /> Create User</Button>}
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
        searchPlaceholder="Search name, email, or title..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
      />

      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="max-w-xl">
          <DialogHeader><DialogTitle>{editing ? `Edit User — ${editing.email}` : 'Create User'}</DialogTitle></DialogHeader>
          <form onSubmit={(e) => { e.preventDefault(); saveMutation.mutate(); }} className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {!editing && (
                <div className="space-y-1 sm:col-span-2"><Label>Email *</Label><Input type="email" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
              )}
              <div className="space-y-1"><Label>Full Name *</Label><Input required value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} /></div>
              <div className="space-y-1"><Label>Job Title</Label><Input value={form.job_title} onChange={(e) => setForm({ ...form, job_title: e.target.value })} /></div>
              <div className="space-y-1 sm:col-span-2">
                <Label>{editing ? 'Reset Password (optional, min 8 chars)' : 'Initial Password * (min 8 chars)'}</Label>
                <Input type="password" required={!editing} minLength={8} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label>Assigned Roles *</Label>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-40 overflow-y-auto border rounded-md p-2.5">
                {roles.map((r) => (
                  <label key={r.id} className="flex items-center gap-2 text-xs min-h-[36px] sm:min-h-0 cursor-pointer">
                    <input
                      type="checkbox"
                      className="h-4 w-4 shrink-0"
                      checked={form.role_ids.includes(r.id)}
                      onChange={() => setForm((f) => ({ ...f, role_ids: toggleId(f.role_ids, r.id) }))}
                    />
                    {r.name}
                  </label>
                ))}
              </div>
            </div>

            <div className="space-y-2">
              <label className="flex items-center gap-2 text-xs font-medium min-h-[44px] sm:min-h-0 cursor-pointer">
                <input
                  type="checkbox"
                  className="h-4 w-4 shrink-0"
                  checked={form.all_branches_access}
                  onChange={(e) => setForm({ ...form, all_branches_access: e.target.checked })}
                />
                Grant Organization-Wide Access (All Branches)
              </label>
              {!form.all_branches_access && (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 border rounded-md p-2.5">
                  {branches.map((b) => (
                    <label key={b.id} className="flex items-center gap-2 text-xs min-h-[36px] sm:min-h-0 cursor-pointer">
                      <input
                        type="checkbox"
                        className="h-4 w-4 shrink-0"
                        checked={form.branch_ids.includes(b.id)}
                        onChange={() => setForm((f) => ({ ...f, branch_ids: toggleId(f.branch_ids, b.id) }))}
                      />
                      {b.code} — {b.name}
                    </label>
                  ))}
                </div>
              )}
            </div>

            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={saveMutation.isPending}>Save User</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function RolesPage() {
  const { notify } = useApp();
  const qc = useQueryClient();
  const [selectedRole, setSelectedRole] = useState<Role | null>(null);
  const [perms, setPerms] = useState<string[]>([]);
  const [name, setName] = useState('');
  const [desc, setDesc] = useState('');

  const { data: roles = [] } = useQuery({ queryKey: ['roles'], queryFn: () => apiRequest<Role[]>('/roles') });
  const { data: allPerms = [] } = useQuery({ queryKey: ['permissions'], queryFn: () => apiRequest<Permission[]>('/permissions') });

  const openRole = (r: Role) => {
    setSelectedRole(r);
    setName(r.name);
    setDesc(r.description);
    setPerms(r.permissions || []);
  };

  const saveMutation = useMutation({
    mutationFn: () => {
      if (!selectedRole) throw new Error('none');
      return apiRequest<Role>(`/roles/${selectedRole.id}`, {
        method: 'PUT',
        body: { slug: selectedRole.slug, name, description: desc, permissions: perms },
      });
    },
    onSuccess: (r) => {
      notify('success', 'Role permissions updated', r.name);
      setSelectedRole(null);
      void qc.invalidateQueries({ queryKey: ['roles'] });
    },
    onError: (err) => notify('error', 'Failed to update role', err instanceof Error ? err.message : 'Error'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Roles & Fine-Grained Permissions"
        description="Configure backend-enforced RBAC permission matrices across all 7 enterprise roles."
      />

      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        {roles.map((r) => (
          <Card key={r.id} className="flex flex-col justify-between">
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle className="text-base flex items-center gap-2"><Shield className="h-4 w-4 text-gold shrink-0" /> {r.name}</CardTitle>
                {r.is_system && <Badge variant="outline">System</Badge>}
              </div>
              <CardDescription>{r.description}</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t text-xs">
              <span className="text-muted-foreground">{r.permissions.length} permissions enabled</span>
              <Button size="sm" variant="outline" onClick={() => openRole(r)}>Configure</Button>
            </CardContent>
          </Card>
        ))}
      </div>

      <Dialog open={!!selectedRole} onOpenChange={(o) => !o && setSelectedRole(null)}>
        <DialogContent className="max-w-3xl">
          <DialogHeader><DialogTitle>Configure Permissions — {selectedRole?.name}</DialogTitle></DialogHeader>
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>Role Name</Label><Input value={name} onChange={(e) => setName(e.target.value)} /></div>
              <div className="space-y-1"><Label>Description</Label><Input value={desc} onChange={(e) => setDesc(e.target.value)} /></div>
            </div>
            <div className="max-h-80 overflow-y-auto border rounded-md p-3 grid grid-cols-1 sm:grid-cols-2 gap-2">
              {allPerms.map((p) => (
                <label key={p.id} className="flex items-start gap-2 text-xs min-h-[36px] sm:min-h-0 cursor-pointer">
                  <input
                    type="checkbox"
                    className="h-4 w-4 shrink-0 mt-0.5"
                    checked={perms.includes(p.code)}
                    onChange={() => setPerms((prev) => (prev.includes(p.code) ? prev.filter((x) => x !== p.code) : [...prev, p.code]))}
                  />
                  <div className="min-w-0">
                    <span className="font-mono font-medium break-all">{p.code}</span>
                    <p className="text-muted-foreground">{p.description}</p>
                  </div>
                </label>
              ))}
            </div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button variant="outline" onClick={() => setSelectedRole(null)}>Cancel</Button>
              <Button onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>Save Permissions</Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function AuditLogsPage() {
  const { selectedBranchId } = useApp();
  const [search, setSearch] = useState('');
  const [entityType, setEntityType] = useState('');
  const [page, setPage] = useState(1);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['audit-logs', selectedBranchId, search, entityType, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '30' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (entityType) qs.set('entity_type', entityType);
      return apiRequest<PageResult<AuditLog>>(`/audit-logs?${qs.toString()}`);
    },
  });

  const columns: ColumnDef<AuditLog>[] = [
    { key: 'time', header: 'UTC Timestamp', render: (r) => <span className="text-xs text-muted-foreground">{formatDateTime(r.created_at)}</span> },
    { key: 'user', header: 'Actor', render: (r) => <div><p className="text-xs font-medium">{r.user_name || 'System'}</p><p className="text-[11px] text-muted-foreground">{r.ip_address}</p></div> },
    { key: 'act', header: 'Action', render: (r) => <Badge variant="secondary">{r.action}</Badge> },
    { key: 'ent', header: 'Entity & Doc #', render: (r) => <div><span className="text-xs font-medium">{r.entity_type}</span> {r.document_number && <CopyableCode value={r.document_number} />}</div> },
    { key: 'br', header: 'Branch', render: (r) => <span className="text-xs">{r.branch_name || 'Organization'}</span> },
    { key: 'corr', header: 'Correlation ID', render: (r) => <span className="font-mono text-[11px] text-muted-foreground">{r.correlation_id?.slice(0, 12) || '—'}</span> },
  ];

  return (
    <div className="space-y-6">
      <PageHeader title="System Audit Trail" description="Immutable compliance trail of user actions, approvals, document postings, and configuration updates." />
      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search document #, user, or action..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <SelectField value={entityType} onChange={(e) => { setEntityType(e.target.value); setPage(1); }} className="w-full sm:w-44">
            <option value="">All Entities</option>
            {['PURCHASE_ORDER', 'GRN', 'STOCK_TRANSFER', 'STOCK_ADJUSTMENT', 'STOCK_COUNT', 'STOCK_RESERVATION', 'BATCH', 'PRODUCT', 'SUPPLIER', 'USER', 'ROLE', 'BRANCH'].map((e) => (
              <option key={e} value={e}>{e}</option>
            ))}
          </SelectField>
        }
      />
    </div>
  );
}

export function OrganizationSettingsPage() {
  const { notify } = useApp();
  const qc = useQueryClient();
  const { data: org, isLoading } = useQuery({ queryKey: ['organization'], queryFn: () => apiRequest<Organization>('/organization') });
  const [form, setForm] = useState({
    name: '', legal_name: '', tax_id: '', base_currency: 'USD', timezone: 'UTC', email: '', phone: '', address: '',
    near_expiry_days: 30, adjustment_approval_threshold: 500,
  });

  useEffect(() => {
    if (org) {
      const s = (org.settings || {}) as Record<string, number>;
      setForm({
        name: org.name,
        legal_name: org.legal_name,
        tax_id: org.tax_id,
        base_currency: org.base_currency,
        timezone: org.timezone,
        email: org.email,
        phone: org.phone,
        address: org.address,
        near_expiry_days: Number(s.near_expiry_days ?? 30),
        adjustment_approval_threshold: Number(s.adjustment_approval_threshold ?? 500),
      });
    }
  }, [org]);

  const saveMutation = useMutation({
    mutationFn: () =>
      apiRequest<Organization>('/organization', {
        method: 'PUT',
        body: {
          name: form.name,
          legal_name: form.legal_name,
          tax_id: form.tax_id,
          base_currency: form.base_currency,
          timezone: form.timezone,
          email: form.email,
          phone: form.phone,
          address: form.address,
          settings: {
            near_expiry_days: form.near_expiry_days,
            adjustment_approval_threshold: form.adjustment_approval_threshold,
            allow_negative_stock: false,
          },
        },
      }),
    onSuccess: () => {
      notify('success', 'Organization settings saved');
      void qc.invalidateQueries({ queryKey: ['organization'] });
    },
    onError: (err) => notify('error', 'Save failed', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading) return <div className="h-48 rounded-lg border bg-card animate-pulse" />;

  return (
    <div className="space-y-6">
      <PageHeader title="Organization Profile & Policy" description="Configure global corporate details, base currency, expiry horizons, and adjustment governance." />
      <Card>
        <CardContent className="pt-6">
          <form onSubmit={(e) => { e.preventDefault(); saveMutation.mutate(); }} className="space-y-4 max-w-2xl">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1"><Label>Organization Name *</Label><Input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></div>
              <div className="space-y-1"><Label>Legal Name</Label><Input value={form.legal_name} onChange={(e) => setForm({ ...form, legal_name: e.target.value })} /></div>
              <div className="space-y-1"><Label>Tax / VAT ID</Label><Input value={form.tax_id} onChange={(e) => setForm({ ...form, tax_id: e.target.value })} /></div>
              <div className="space-y-1"><Label>Base Currency (ISO-3)</Label><Input maxLength={3} required value={form.base_currency} onChange={(e) => setForm({ ...form, base_currency: e.target.value.toUpperCase() })} /></div>
              <div className="space-y-1"><Label>Timezone</Label><Input required value={form.timezone} onChange={(e) => setForm({ ...form, timezone: e.target.value })} /></div>
              <div className="space-y-1"><Label>Contact Email</Label><Input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
              <div className="space-y-1"><Label>Near-Expiry Alert Window (days)</Label><Input type="number" min="1" value={form.near_expiry_days} onChange={(e) => setForm({ ...form, near_expiry_days: Number(e.target.value) })} /></div>
              <div className="space-y-1"><Label>Adjustment Approval Threshold ({form.base_currency})</Label><Input type="number" min="0" value={form.adjustment_approval_threshold} onChange={(e) => setForm({ ...form, adjustment_approval_threshold: Number(e.target.value) })} /></div>
            </div>
            <div className="space-y-1"><Label>Corporate Address</Label><Input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} /></div>
            <PermissionGate permission="org:manage">
              <Button type="submit" disabled={saveMutation.isPending}>{saveMutation.isPending ? 'Saving...' : 'Save Settings'}</Button>
            </PermissionGate>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
