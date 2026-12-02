import React, { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { Download, Plus, Upload } from 'lucide-react';
import { apiRequest, downloadFile } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { PageResult, Product, ProductCategory, ProductUnit } from '@/types/api';
import { formatCurrency, formatNumber } from '@/lib/utils';
import { CopyableCode, DataTable, PageHeader, PermissionGate, StatusBadge, type ColumnDef } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input, Label, SelectField, Textarea } from '@/components/ui/input';
import { Badge } from '@/components/ui/badge';

const productSchema = z.object({
  sku: z.string().min(1, 'SKU is required'),
  barcode: z.string().optional(),
  name: z.string().min(1, 'Name is required'),
  brand: z.string().optional(),
  category_id: z.string().optional(),
  base_unit_id: z.string().min(1, 'Base unit is required'),
  description: z.string().optional(),
  purchase_price: z.string().default('0'),
  selling_price: z.string().default('0'),
  tax_rate: z.string().default('0'),
  min_stock_level: z.string().default('0'),
  reorder_point: z.string().default('0'),
  max_stock_level: z.string().default('0'),
  safety_stock: z.string().default('0'),
  lead_time_days: z.coerce.number().min(0).default(7),
  track_batch: z.boolean().default(false),
  track_expiry: z.boolean().default(false),
});

type ProductForm = z.infer<typeof productSchema>;

export function ProductsPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState(searchParams.get('search') || '');
  const [categoryId, setCategoryId] = useState('');
  const [activeFilter, setActiveFilter] = useState('true');
  const [page, setPage] = useState(1);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingProduct, setEditingProduct] = useState<Product | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [csvFile, setCsvFile] = useState<File | null>(null);
  const [importResult, setImportResult] = useState<{ imported: number; errors: string[] } | null>(null);

  const { data: categories = [] } = useQuery({
    queryKey: ['categories'],
    queryFn: () => apiRequest<ProductCategory[]>('/categories'),
  });

  const { data: units = [] } = useQuery({
    queryKey: ['units'],
    queryFn: () => apiRequest<ProductUnit[]>('/units'),
  });

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['products', page, search, categoryId, activeFilter],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '20' });
      if (search) qs.set('search', search);
      if (categoryId) qs.set('category_id', categoryId);
      if (activeFilter) qs.set('is_active', activeFilter);
      return apiRequest<PageResult<Product>>(`/products?${qs.toString()}`);
    },
  });

  const form = useForm<ProductForm>({
    resolver: zodResolver(productSchema),
    defaultValues: {
      sku: '', barcode: '', name: '', brand: '', category_id: '', base_unit_id: '',
      description: '', purchase_price: '0', selling_price: '0', tax_rate: '0',
      min_stock_level: '10', reorder_point: '25', max_stock_level: '150', safety_stock: '10',
      lead_time_days: 7, track_batch: false, track_expiry: false,
    },
  });

  const openCreate = () => {
    setEditingProduct(null);
    form.reset({
      sku: '', barcode: '', name: '', brand: '', category_id: '', base_unit_id: units[0]?.id || '',
      description: '', purchase_price: '0', selling_price: '0', tax_rate: '0',
      min_stock_level: '10', reorder_point: '25', max_stock_level: '150', safety_stock: '10',
      lead_time_days: 7, track_batch: false, track_expiry: false,
    });
    setModalOpen(true);
  };

  const openEdit = (p: Product, e: React.MouseEvent) => {
    e.stopPropagation();
    setEditingProduct(p);
    form.reset({
      sku: p.sku,
      barcode: p.barcode,
      name: p.name,
      brand: p.brand,
      category_id: p.category_id || '',
      base_unit_id: p.base_unit_id,
      description: p.description,
      purchase_price: p.purchase_price,
      selling_price: p.selling_price,
      tax_rate: p.tax_rate,
      min_stock_level: p.min_stock_level,
      reorder_point: p.reorder_point,
      max_stock_level: p.max_stock_level,
      safety_stock: p.safety_stock,
      lead_time_days: p.lead_time_days,
      track_batch: p.track_batch,
      track_expiry: p.track_expiry,
    });
    setModalOpen(true);
  };

  const saveMutation = useMutation({
    mutationFn: (vals: ProductForm) => {
      const payload = {
        ...vals,
        category_id: vals.category_id || null,
        track_batch: vals.track_expiry ? true : vals.track_batch,
      };
      if (editingProduct) {
        return apiRequest<Product>(`/products/${editingProduct.id}`, { method: 'PUT', body: payload });
      }
      return apiRequest<Product>('/products', { method: 'POST', body: payload });
    },
    onSuccess: (prod) => {
      notify('success', editingProduct ? 'Product updated' : 'Product created', `${prod.sku} — ${prod.name}`);
      setModalOpen(false);
      void qc.invalidateQueries({ queryKey: ['products'] });
    },
    onError: (err) => notify('error', 'Failed to save product', err instanceof Error ? err.message : 'Error'),
  });

  const handleImportCSV = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!csvFile) return;
    const fd = new FormData();
    fd.append('file', csvFile);
    try {
      const res = await apiRequest<{ imported: number; errors: string[] }>('/products/import', {
        method: 'POST',
        body: fd,
        isFormData: true,
      });
      setImportResult(res);
      notify('success', `Imported ${res.imported} products`);
      void qc.invalidateQueries({ queryKey: ['products'] });
    } catch (err) {
      notify('error', 'CSV import failed', err instanceof Error ? err.message : 'Error');
    }
  };

  const columns: ColumnDef<Product>[] = [
    {
      key: 'sku',
      header: 'SKU & Barcode',
      render: (r) => (
        <div>
          <CopyableCode value={r.sku} />
          {r.barcode && <p className="text-[11px] font-mono text-muted-foreground">{r.barcode}</p>}
        </div>
      ),
    },
    {
      key: 'name',
      header: 'Product',
      render: (r) => (
        <div>
          <p className="font-medium">{r.name}</p>
          <p className="text-xs text-muted-foreground">
            {r.category_name || 'Uncategorized'} {r.brand ? `· ${r.brand}` : ''}
          </p>
        </div>
      ),
    },
    {
      key: 'tracking',
      header: 'Controls',
      render: (r) => (
        <div className="flex flex-wrap gap-1">
          <Badge variant="outline">{r.base_unit_code}</Badge>
          {r.track_batch && <Badge variant="secondary">Batch</Badge>}
          {r.track_expiry && <Badge variant="gold">Expiry</Badge>}
        </div>
      ),
    },
    {
      key: 'cost',
      header: 'Cost / Price',
      align: 'right',
      render: (r) => (
        <div>
          <p className="font-medium">{formatCurrency(r.purchase_price)}</p>
          <p className="text-xs text-muted-foreground">Sell {formatCurrency(r.selling_price)}</p>
        </div>
      ),
    },
    {
      key: 'avail',
      header: 'Available / On-Hand',
      align: 'right',
      render: (r) => (
        <div>
          <p className="font-semibold">{formatNumber(r.total_available, 0)}</p>
          <p className="text-xs text-muted-foreground">On-hand {formatNumber(r.total_on_hand, 0)}</p>
        </div>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusBadge status={r.is_active ? 'ACTIVE' : 'INACTIVE'} />,
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (r) => (
        <PermissionGate permission="products:write">
          <Button variant="ghost" size="sm" onClick={(e) => openEdit(r, e)}>
            Edit
          </Button>
        </PermissionGate>
      ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Product Master Catalog"
        description="Centralized SKU, barcode, unit-of-measure, batch/expiry policy, and replenishment thresholds."
        actions={
          <>
            <PermissionGate permission="products:export">
              <Button variant="outline" onClick={() => void downloadFile('/products/export', 'products-export.csv')}>
                <Download className="h-4 w-4" /> Export CSV
              </Button>
            </PermissionGate>
            <PermissionGate permission="products:import">
              <Button variant="outline" onClick={() => { setImportResult(null); setImportOpen(true); }}>
                <Upload className="h-4 w-4" /> Bulk CSV Import
              </Button>
            </PermissionGate>
            <PermissionGate permission="products:write">
              <Button onClick={openCreate}>
                <Plus className="h-4 w-4" /> New Product
              </Button>
            </PermissionGate>
          </>
        }
      />

      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        onRowClick={(r) => navigate(`/products/${r.id}`)}
        search={search}
        onSearchChange={(val) => { setSearch(val); setPage(1); }}
        searchPlaceholder="Search by name, SKU, barcode, or brand..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <>
            <SelectField value={categoryId} onChange={(e) => { setCategoryId(e.target.value); setPage(1); }} className="w-full sm:w-44">
              <option value="">All Categories</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>{c.name}</option>
              ))}
            </SelectField>
            <SelectField value={activeFilter} onChange={(e) => { setActiveFilter(e.target.value); setPage(1); }} className="w-full sm:w-32">
              <option value="true">Active Only</option>
              <option value="false">Archived</option>
              <option value="">All Status</option>
            </SelectField>
          </>
        }
      />

      {/* Create / Edit Modal */}
      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{editingProduct ? `Edit Product — ${editingProduct.sku}` : 'Create Product'}</DialogTitle>
          </DialogHeader>
          <form onSubmit={form.handleSubmit((vals) => saveMutation.mutate(vals))} className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1"><Label>SKU *</Label><Input {...form.register('sku')} /></div>
              <div className="space-y-1"><Label>Barcode</Label><Input {...form.register('barcode')} /></div>
              <div className="space-y-1 sm:col-span-2"><Label>Product Name *</Label><Input {...form.register('name')} /></div>
              <div className="space-y-1">
                <Label>Category</Label>
                <SelectField {...form.register('category_id')}>
                  <option value="">Uncategorized</option>
                  {categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1">
                <Label>Base Unit *</Label>
                <SelectField {...form.register('base_unit_id')}>
                  {units.map((u) => <option key={u.id} value={u.id}>{u.code} — {u.name}</option>)}
                </SelectField>
              </div>
              <div className="space-y-1"><Label>Brand</Label><Input {...form.register('brand')} /></div>
              <div className="space-y-1"><Label>Lead Time (days)</Label><Input type="number" {...form.register('lead_time_days')} /></div>
              <div className="space-y-1"><Label>Purchase Price</Label><Input type="number" step="0.01" {...form.register('purchase_price')} /></div>
              <div className="space-y-1"><Label>Selling Price</Label><Input type="number" step="0.01" {...form.register('selling_price')} /></div>
              <div className="space-y-1"><Label>Reorder Point</Label><Input type="number" step="1" {...form.register('reorder_point')} /></div>
              <div className="space-y-1"><Label>Safety Stock</Label><Input type="number" step="1" {...form.register('safety_stock')} /></div>
              <div className="space-y-1"><Label>Min Stock Level</Label><Input type="number" step="1" {...form.register('min_stock_level')} /></div>
              <div className="space-y-1"><Label>Max Stock Level</Label><Input type="number" step="1" {...form.register('max_stock_level')} /></div>
            </div>
            <div className="space-y-1">
              <Label>Description</Label>
              <Textarea {...form.register('description')} />
            </div>
            <div className="flex flex-wrap gap-4 sm:gap-6 pt-1">
              <label className="flex items-center gap-2 text-sm min-h-[44px] sm:min-h-0 cursor-pointer">
                <input type="checkbox" className="h-4 w-4 shrink-0" {...form.register('track_batch')} /> Track Batch / Lot Numbers
              </label>
              <label className="flex items-center gap-2 text-sm min-h-[44px] sm:min-h-0 cursor-pointer">
                <input type="checkbox" className="h-4 w-4 shrink-0" {...form.register('track_expiry')} /> Track Expiry Dates (FEFO)
              </label>
            </div>
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={saveMutation.isPending}>{saveMutation.isPending ? 'Saving...' : 'Save Product'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      {/* Bulk CSV Import Modal */}
      <Dialog open={importOpen} onOpenChange={setImportOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Bulk Import Products (CSV)</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleImportCSV} className="space-y-4">
            <p className="text-xs text-muted-foreground">
              Required columns: <code className="font-mono">sku, name, unit_code</code>. Optional: <code className="font-mono">barcode, category_code, brand, purchase_price, selling_price, reorder_point, safety_stock, track_batch, track_expiry</code>.
            </p>
            <Input type="file" accept=".csv" onChange={(e) => setCsvFile(e.target.files?.[0] || null)} />
            {importResult && (
              <div className="rounded-md border bg-secondary/40 p-3 text-xs space-y-1">
                <p className="font-semibold">Imported {importResult.imported} products</p>
                {importResult.errors?.map((err, i) => (
                  <p key={i} className="text-destructive">{err}</p>
                ))}
              </div>
            )}
            <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setImportOpen(false)}>Close</Button>
              <Button type="submit" disabled={!csvFile}>Upload &amp; Import</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
