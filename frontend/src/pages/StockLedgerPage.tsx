import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ShieldAlert, Undo2 } from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { PageResult, StockLedgerEntry } from '@/types/api';
import { formatDateTime, formatNumber } from '@/lib/utils';
import { ConfirmActionDialog, CopyableCode, DataTable, PageHeader, PermissionGate, type ColumnDef } from '@/components/common/CommonComponents';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { SelectField } from '@/components/ui/input';

export function StockLedgerPage() {
  const [searchParams] = useSearchParams();
  const { selectedBranchId, notify } = useApp();
  const qc = useQueryClient();

  const [search, setSearch] = useState(searchParams.get('search') || '');
  const [txnType, setTxnType] = useState('');
  const [bucket, setBucket] = useState('');
  const [page, setPage] = useState(1);
  const [reverseTarget, setReverseTarget] = useState<StockLedgerEntry | null>(null);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['stock-ledger', selectedBranchId, search, txnType, bucket, page],
    queryFn: () => {
      const qs = new URLSearchParams({ page: String(page), page_size: '30' });
      if (selectedBranchId) qs.set('branch_id', selectedBranchId);
      if (search) qs.set('search', search);
      if (txnType) qs.set('transaction_type', txnType);
      if (bucket) qs.set('balance_bucket', bucket);
      return apiRequest<PageResult<StockLedgerEntry>>(`/stock-ledger?${qs.toString()}`);
    },
  });

  const reverseMutation = useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      apiRequest<StockLedgerEntry>(`/stock-ledger/${id}/reverse`, { method: 'POST', body: { reason } }),
    onSuccess: (rev) => {
      notify('success', 'Reversing transaction posted', `Created ${rev.transaction_number}`);
      setReverseTarget(null);
      void qc.invalidateQueries({ queryKey: ['stock-ledger'] });
      void qc.invalidateQueries({ queryKey: ['inventory-balances'] });
    },
    onError: (err) => notify('error', 'Reversal blocked', err instanceof Error ? err.message : 'Unable to reverse entry'),
  });

  const columns: ColumnDef<StockLedgerEntry>[] = [
    { key: 'txn', header: 'Txn ID', render: (r) => <CopyableCode value={r.transaction_number} /> },
    { key: 'date', header: 'UTC Timestamp', render: (r) => <span className="text-xs text-muted-foreground">{formatDateTime(r.transaction_date)}</span> },
    {
      key: 'prod',
      header: 'Product',
      render: (r) => (
        <div>
          <p className="font-medium">{r.product_name}</p>
          <p className="text-xs font-mono text-muted-foreground">{r.sku} {r.batch_number ? `· Lot ${r.batch_number}` : ''}</p>
        </div>
      ),
    },
    { key: 'loc', header: 'Branch / Warehouse', render: (r) => <span className="text-xs">{r.branch_name} · {r.warehouse_name}</span> },
    {
      key: 'type',
      header: 'Type & Bucket',
      render: (r) => (
        <div className="flex flex-col gap-0.5">
          <span className="text-xs font-medium">{r.transaction_type}</span>
          <Badge variant="outline" className="w-fit text-[10px]">{r.balance_bucket}</Badge>
        </div>
      ),
    },
    {
      key: 'delta',
      header: 'Qty Change',
      align: 'right',
      render: (r) => {
        const n = Number(r.quantity_change);
        return (
          <span className={`font-mono font-semibold ${n > 0 ? 'text-emerald-700 dark:text-[#91A58D]' : 'text-destructive'}`}>
            {n > 0 ? `+${formatNumber(r.quantity_change, 2)}` : formatNumber(r.quantity_change, 2)}
          </span>
        );
      },
    },
    { key: 'after', header: 'Balance After', align: 'right', render: (r) => <span className="font-mono">{formatNumber(r.balance_after, 2)}</span> },
    { key: 'ref', header: 'Reference', render: (r) => <span className="text-xs font-mono">{r.reference_number || r.reference_type}</span> },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (r) =>
        !r.reversal_of_id && (
          <PermissionGate permission="inventory:approve_adjustment">
            <Button variant="ghost" size="sm" className="min-w-[44px] sm:min-w-0" onClick={() => setReverseTarget(r)} title="Create reversing entry" aria-label="Create reversing entry">
              <Undo2 className="h-3.5 w-3.5" />
            </Button>
          </PermissionGate>
        ),
    },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Immutable Stock Ledger"
        description="Append-only transaction log of every stock mutation across all branches and warehouses."
      />

      <div className="rounded-lg border border-gold/40 bg-gold-muted/50 px-4 py-2.5 flex items-start sm:items-center gap-2.5 text-xs dark:border-[#63402D] dark:bg-[#29211C] dark:text-[#E5E0DA]">
        <ShieldAlert className="h-4 w-4 text-gold shrink-0 mt-0.5 sm:mt-0" />
        <span>
          <strong>Ledger Immutability Policy:</strong> Posted ledger entries are locked at the database trigger level and cannot be edited or deleted. Corrections require an auditable reversing transaction.
        </span>
      </div>

      <DataTable
        columns={columns}
        data={data?.items || []}
        loading={isLoading}
        error={error}
        onRetry={() => void refetch()}
        rowKey={(r) => r.id}
        search={search}
        onSearchChange={(v) => { setSearch(v); setPage(1); }}
        searchPlaceholder="Search TXN-#, SKU, product, batch, or ref..."
        page={data?.page}
        totalPages={data?.total_pages}
        total={data?.total}
        onPageChange={setPage}
        filters={
          <>
            <SelectField value={txnType} onChange={(e) => { setTxnType(e.target.value); setPage(1); }} className="w-full sm:w-44">
              <option value="">All Transaction Types</option>
              {['PURCHASE_RECEIPT', 'PO_INCOMING', 'PO_INCOMING_RELEASE', 'STOCK_ISSUE', 'TRANSFER_OUT', 'TRANSFER_IN', 'IN_TRANSIT_IN', 'IN_TRANSIT_OUT', 'RESERVATION', 'RESERVATION_RELEASE', 'STOCK_ADJUSTMENT', 'COUNT_ADJUSTMENT', 'QUARANTINE_IN', 'QUARANTINE_OUT', 'DAMAGE_RECORD', 'REVERSAL'].map((t) => (
                <option key={t} value={t}>{t}</option>
              ))}
            </SelectField>
            <SelectField value={bucket} onChange={(e) => { setBucket(e.target.value); setPage(1); }} className="w-full sm:w-36">
              <option value="">All Buckets</option>
              {['ON_HAND', 'RESERVED', 'INCOMING', 'IN_TRANSIT', 'QUARANTINED', 'DAMAGED'].map((b) => (
                <option key={b} value={b}>{b}</option>
              ))}
            </SelectField>
          </>
        }
      />

      <ConfirmActionDialog
        open={!!reverseTarget}
        onOpenChange={(o) => !o && setReverseTarget(null)}
        title={`Reverse Ledger Entry ${reverseTarget?.transaction_number || ''}`}
        description="This creates a new REVERSAL transaction offsetting the historical entry without modifying or deleting the original record."
        confirmLabel="Post Reversing Entry"
        requireReason
        reasonLabel="Audit Reason for Reversal"
        loading={reverseMutation.isPending}
        onConfirm={(reason) => reverseTarget && reverseMutation.mutate({ id: reverseTarget.id, reason })}
      />
    </div>
  );
}
