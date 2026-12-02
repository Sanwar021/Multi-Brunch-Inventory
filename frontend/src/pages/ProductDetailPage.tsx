import { useParams, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Archive, RotateCcw } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { InventoryBalance, InventoryBatch, PageResult, Product, StockLedgerEntry } from '@/types/api';
import { formatCurrency, formatDateTime, formatNumber } from '@/lib/utils';
import { CopyableCode, KpiCard, PageHeader, PermissionGate, StatusBadge } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';

export function ProductDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { notify } = useApp();
  const qc = useQueryClient();

  const { data: product, isLoading } = useQuery({
    queryKey: ['product', id],
    queryFn: () => apiRequest<Product>(`/products/${id}`),
    enabled: !!id,
  });

  const { data: balances } = useQuery({
    queryKey: ['product-balances', id],
    queryFn: () => apiRequest<PageResult<InventoryBalance>>(`/inventory/balances?product_id=${id}&page_size=100`),
    enabled: !!id,
  });

  const { data: batches } = useQuery({
    queryKey: ['product-batches', id],
    queryFn: () => apiRequest<PageResult<InventoryBatch>>(`/batches?product_id=${id}&page_size=50`),
    enabled: !!id,
  });

  const { data: ledger } = useQuery({
    queryKey: ['product-ledger', id],
    queryFn: () => apiRequest<PageResult<StockLedgerEntry>>(`/stock-ledger?product_id=${id}&page_size=30`),
    enabled: !!id,
  });

  const archiveMutation = useMutation({
    mutationFn: (active: boolean) => apiRequest<Product>(`/products/${id}/archive?active=${active}`, { method: 'POST' }),
    onSuccess: (p) => {
      notify('success', p.is_active ? 'Product restored' : 'Product archived');
      void qc.invalidateQueries({ queryKey: ['product', id] });
    },
    onError: (err) => notify('error', 'Action failed', err instanceof Error ? err.message : 'Error'),
  });

  if (isLoading || !product) {
    return <div className="h-48 rounded-lg border bg-card animate-pulse" />;
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2 text-xs text-muted-foreground">
        <Link to="/products" className="inline-flex items-center gap-1 hover:text-foreground">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Products
        </Link>
      </div>

      <PageHeader
        title={product.name}
        description={`SKU: ${product.sku} · ${product.category_name || 'Uncategorized'} · Base Unit: ${product.base_unit_code}`}
        actions={
          <PermissionGate permission="products:write">
            <Button
              variant="outline"
              onClick={() => archiveMutation.mutate(!product.is_active)}
              disabled={archiveMutation.isPending}
            >
              {product.is_active ? <><Archive className="h-4 w-4" /> Archive</> : <><RotateCcw className="h-4 w-4" /> Restore</>}
            </Button>
          </PermissionGate>
        }
      />

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard title="Total Valuation" value={formatCurrency(product.stock_value)} highlight />
        <KpiCard title="Available Sellable" value={`${formatNumber(product.total_available, 0)} ${product.base_unit_code}`} />
        <KpiCard title="On-Hand Physical" value={`${formatNumber(product.total_on_hand, 0)} ${product.base_unit_code}`} />
        <KpiCard title="Reorder Point / Max" value={`${formatNumber(product.reorder_point, 0)} / ${formatNumber(product.max_stock_level, 0)}`} subtitle={`Safety ${formatNumber(product.safety_stock, 0)} · Lead ${product.lead_time_days}d`} />
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <span>Stock Distribution by Branch &amp; Warehouse</span>
            <div className="flex flex-wrap gap-1.5">
              <StatusBadge status={product.is_active ? 'ACTIVE' : 'INACTIVE'} />
              {product.track_batch && <Badge variant="secondary">Batch Tracked</Badge>}
              {product.track_expiry && <Badge variant="gold">Expiry Tracked</Badge>}
            </div>
          </CardTitle>
        </CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">Branch / Warehouse</th>
                <th className="px-4 py-2.5 text-left">Batch</th>
                <th className="px-4 py-2.5 text-right">On-Hand</th>
                <th className="px-4 py-2.5 text-right">Reserved</th>
                <th className="px-4 py-2.5 text-right">Available</th>
                <th className="px-4 py-2.5 text-right">Incoming</th>
                <th className="px-4 py-2.5 text-right">In Transit</th>
                <th className="px-4 py-2.5 text-right">Value</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(balances?.items || []).map((b) => (
                <tr key={b.id}>
                  <td className="px-4 py-2.5"><span className="font-medium">{b.branch_name}</span> · <span className="text-muted-foreground">{b.warehouse_name}</span></td>
                  <td className="px-4 py-2.5 font-mono text-xs">{b.batch_number || '—'}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(b.on_hand_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(b.reserved_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-semibold">{formatNumber(b.effective_available_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(b.incoming_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(b.in_transit_qty, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums">{formatCurrency(b.stock_value)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>

      {(batches?.items.length || 0) > 0 && (
        <Card>
          <CardHeader><CardTitle>Batch &amp; Expiry Lots</CardTitle></CardHeader>
          <CardContent className="p-0 overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                  <th className="px-4 py-2.5 text-left">Batch #</th>
                  <th className="px-4 py-2.5 text-left">Branch / Warehouse</th>
                  <th className="px-4 py-2.5 text-left">Expiry Date</th>
                  <th className="px-4 py-2.5 text-right">Available</th>
                  <th className="px-4 py-2.5 text-left">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {batches!.items.map((bt) => (
                  <tr key={bt.id}>
                    <td className="px-4 py-2.5 font-mono text-xs"><Link to={`/inventory/batches/${bt.id}`} className="underline">{bt.batch_number}</Link></td>
                    <td className="px-4 py-2.5">{bt.branch_name} · {bt.warehouse_name}</td>
                    <td className="px-4 py-2.5">{bt.expiry_date || '—'}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{formatNumber(bt.available_qty, 0)}</td>
                    <td className="px-4 py-2.5"><StatusBadge status={bt.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader><CardTitle>Recent Immutable Stock Ledger Activity</CardTitle></CardHeader>
        <CardContent className="p-0 overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-y bg-secondary/40 text-xs uppercase text-muted-foreground">
                <th className="px-4 py-2.5 text-left">Txn #</th>
                <th className="px-4 py-2.5 text-left">Timestamp</th>
                <th className="px-4 py-2.5 text-left">Branch / Warehouse</th>
                <th className="px-4 py-2.5 text-left">Type / Bucket</th>
                <th className="px-4 py-2.5 text-right">Change</th>
                <th className="px-4 py-2.5 text-right">Balance After</th>
                <th className="px-4 py-2.5 text-left">Reference</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(ledger?.items || []).map((le) => (
                <tr key={le.id}>
                  <td className="px-4 py-2.5"><CopyableCode value={le.transaction_number} /></td>
                  <td className="px-4 py-2.5 text-xs text-muted-foreground">{formatDateTime(le.transaction_date)}</td>
                  <td className="px-4 py-2.5">{le.branch_name} · {le.warehouse_name}</td>
                  <td className="px-4 py-2.5 text-xs">{le.transaction_type} <span className="text-muted-foreground">({le.balance_bucket})</span></td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-mono">{Number(le.quantity_change) > 0 ? `+${formatNumber(le.quantity_change, 0)}` : formatNumber(le.quantity_change, 0)}</td>
                  <td className="px-4 py-2.5 text-right tabular-nums font-mono">{formatNumber(le.balance_after, 0)}</td>
                  <td className="px-4 py-2.5 font-mono text-xs">{le.reference_number || le.reference_type}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  );
}
