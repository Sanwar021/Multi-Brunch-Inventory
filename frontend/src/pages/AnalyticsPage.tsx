import { useQuery } from '@tanstack/react-query';
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { apiRequest } from '@/lib/api';
import { useApp } from '@/contexts/AppContext';
import type { DashboardMetrics } from '@/types/api';
import { useIsMobile, usePrefersReducedMotion } from '@/lib/responsive';
import { formatCurrency, formatNumber, getCurrencySymbol } from '@/lib/utils';
import { PageHeader } from '@/components/common/CommonComponents';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

export function AnalyticsPage() {
  const { selectedBranchId, darkMode, currency } = useApp();
  const isMobile = useIsMobile();
  const reducedMotion = usePrefersReducedMotion();
  const currSym = getCurrencySymbol(currency);
  const primaryBar = darkMode ? '#D47A45' : '#142648';
  const secondaryBar = darkMode ? '#E39160' : '#B8974A';
  const tickColor = darkMode ? '#AAA39B' : '#5A6270';
  const gridColor = darkMode ? '#292725' : 'hsl(var(--border))';
  const tooltipStyle = {
    backgroundColor: darkMode ? '#242220' : '#FFFFFF',
    borderColor: darkMode ? '#34312E' : '#E6E3DC',
    color: darkMode ? '#F1EEE9' : '#141820',
    borderRadius: '8px',
    fontSize: '12px',
  };
  const { data, isLoading } = useQuery({
    queryKey: ['analytics', selectedBranchId],
    queryFn: () =>
      apiRequest<DashboardMetrics>(
        selectedBranchId ? `/analytics/dashboard?branch_id=${selectedBranchId}` : '/analytics/dashboard',
      ),
  });

  const supplierData = (data?.supplier_comparison || []).map((s) => ({
    name: s.supplier_name.replace(' (Sample)', ''),
    Value: Number(s.total_value),
    Orders: s.po_count,
  }));

  const expiryData = (data?.expiry_analysis || []).map((e) => ({
    bucket: e.bucket,
    Value: Number(e.value),
    Units: Number(e.units),
    Batches: e.count,
  }));

  return (
    <div className="space-y-6">
      <PageHeader
        title="Enterprise Analytics"
        description="Cross-branch performance comparison, supplier spend analysis, and expiry risk exposure."
      />

      {isLoading || !data ? (
        <div className="grid gap-6 lg:grid-cols-2">
          <div className="h-80 rounded-lg border bg-card animate-pulse" />
          <div className="h-80 rounded-lg border bg-card animate-pulse" />
        </div>
      ) : (
        <>
          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle>Supplier Procurement Comparison</CardTitle>
                <CardDescription>Total order value across active vendors</CardDescription>
              </CardHeader>
              <CardContent className="h-72 sm:h-80">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={supplierData} layout="vertical" margin={isMobile ? { top: 4, right: 10, left: 4, bottom: 4 } : { top: 4, right: 20, left: 20, bottom: 4 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} horizontal={false} />
                    <XAxis type="number" tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} tickFormatter={(v) => `${currSym}${Math.round(v / 1000)}k`} />
                    <YAxis
                      type="category"
                      dataKey="name"
                      width={isMobile ? 92 : 145}
                      tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }}
                      tickFormatter={(v: string) => (isMobile && v.length > 13 ? `${v.slice(0, 12)}…` : v)}
                    />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val: number) => formatCurrency(val)} />
                    <Bar dataKey="Value" fill={primaryBar} radius={[0, 4, 4, 0]} isAnimationActive={!reducedMotion} />
                  </BarChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Expiry Horizon Valuation</CardTitle>
                <CardDescription>Stock value exposed across expiration windows</CardDescription>
              </CardHeader>
              <CardContent className="h-72 sm:h-80">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={expiryData} margin={isMobile ? { top: 8, right: 8, left: -4, bottom: 14 } : { top: 8, right: 12, left: 0, bottom: 8 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                    <XAxis
                      dataKey="bucket"
                      interval={0}
                      angle={isMobile ? -18 : 0}
                      textAnchor={isMobile ? 'end' : 'middle'}
                      height={isMobile ? 42 : 30}
                      tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }}
                    />
                    <YAxis width={isMobile ? 48 : 60} tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} tickFormatter={(v) => `${currSym}${v}`} />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val: number) => formatCurrency(val)} />
                    <Bar dataKey="Value" fill={secondaryBar} radius={[4, 4, 0, 0]} isAnimationActive={!reducedMotion} />
                  </BarChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
          </div>

          <Card>
            <CardHeader>
              <CardTitle>Branch Performance Comparison</CardTitle>
              <CardDescription>Stock value, sellable availability, in-transit pipeline, and low-stock SKUs per branch</CardDescription>
            </CardHeader>
            <CardContent className="overflow-x-auto p-0">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-y bg-secondary/40 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    <th className="px-4 py-3 text-left">Branch</th>
                    <th className="px-4 py-3 text-right">Stock Value</th>
                    <th className="px-4 py-3 text-right">Available Units</th>
                    <th className="px-4 py-3 text-right">In-Transit Inbound</th>
                    <th className="px-4 py-3 text-right">Low-Stock SKUs</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {data.branch_comparison.map((b) => (
                    <tr key={b.branch_name} className="hover:bg-secondary/30">
                      <td className="px-4 py-3 font-medium">{b.branch_name}</td>
                      <td className="px-4 py-3 text-right tabular-nums font-medium">{formatCurrency(b.stock_value)}</td>
                      <td className="px-4 py-3 text-right tabular-nums">{formatNumber(b.available_units, 0)}</td>
                      <td className="px-4 py-3 text-right tabular-nums">{formatNumber(b.in_transit_units, 0)}</td>
                      <td className="px-4 py-3 text-right tabular-nums">{b.low_stock_skus}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
