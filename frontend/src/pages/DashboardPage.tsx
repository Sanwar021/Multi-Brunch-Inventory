import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowLeftRight,
  Boxes,
  ClipboardList,
  DollarSign,
  FileCheck2,
  Package,
  Sparkles,
  TrendingUp,
  Truck,
} from 'lucide-react';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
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
import { KpiCard, PageHeader } from '@/components/common/CommonComponents';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

const LIGHT_CHART_COLORS = ['#142648', '#B8974A', '#3B62A8', '#6B7280', '#2E6F5E', '#8F6A2E'];
const DARK_CHART_COLORS = ['#D47A45', '#E39160', '#B9AA98', '#899C85', '#84919A', '#77736D'];

export function DashboardPage() {
  const { selectedBranchId, darkMode, currency } = useApp();
  const isMobile = useIsMobile();
  const reducedMotion = usePrefersReducedMotion();
  const currSym = getCurrencySymbol(currency);
  const primaryBar = darkMode ? '#D47A45' : '#142648';
  const secondaryBar = darkMode ? '#E39160' : '#B8974A';
  const transferLine = darkMode ? '#B9AA98' : '#3B62A8';
  const chartColors = darkMode ? DARK_CHART_COLORS : LIGHT_CHART_COLORS;
  const tickColor = darkMode ? '#AAA39B' : '#5A6270';
  const gridColor = darkMode ? '#292725' : 'hsl(var(--border))';
  const tooltipStyle = {
    backgroundColor: darkMode ? '#242220' : '#FFFFFF',
    borderColor: darkMode ? '#34312E' : '#E6E3DC',
    color: darkMode ? '#F1EEE9' : '#141820',
    borderRadius: '8px',
    fontSize: '12px',
  };

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['dashboard', selectedBranchId],
    queryFn: () =>
      apiRequest<DashboardMetrics>(
        selectedBranchId ? `/analytics/dashboard?branch_id=${selectedBranchId}` : '/analytics/dashboard',
      ),
  });

  const branchChart = (data?.inventory_value_by_branch || []).map((b) => ({
    name: b.branch_name.replace(' (Sample)', ''),
    value: Number(b.value),
    units: Number(b.units),
  }));

  const categoryChart = (data?.stock_by_category || []).map((c) => ({
    name: c.category,
    value: Number(c.value),
    units: Number(c.units),
  }));

  const movementChart = (data?.stock_movement_trends || []).map((m) => ({
    date: m.date.slice(5),
    Inbound: Number(m.inbound),
    Outbound: Number(m.outbound),
    Transfer: Number(m.transfer),
  }));

  const purchaseChart = (data?.monthly_purchase_trends || []).map((p) => ({
    month: p.month,
    Value: Number(p.value),
    Orders: p.count,
  }));

  return (
    <div className="space-y-6">
      <PageHeader
        title="Executive Operations Overview"
        description="Real-time stock valuation, procurement pipeline, and multi-branch inventory integrity."
        actions={
          <>
            <Button variant="outline" asChild>
              <Link to="/procurement/reorders">
                <Sparkles className="h-4 w-4 text-gold" /> Reorder Suggestions
              </Link>
            </Button>
            <Button asChild>
              <Link to="/procurement/purchase-orders">
                <ClipboardList className="h-4 w-4" /> Purchase Orders
              </Link>
            </Button>
          </>
        }
      />

      {error ? (
        <Card className="p-6 text-center">
          <p className="text-sm font-medium text-destructive">Unable to load dashboard metrics.</p>
          <Button variant="outline" size="sm" className="mt-3" onClick={() => void refetch()}>
            Retry
          </Button>
        </Card>
      ) : isLoading || !data ? (
        <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="h-28 rounded-lg border bg-card animate-pulse" />
          ))}
        </div>
      ) : (
        <>
          <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
            <KpiCard
              title="Total Inventory Value"
              value={formatCurrency(data.total_inventory_value)}
              subtitle={`${formatNumber(data.total_on_hand_units, 0)} on-hand units across ${data.total_skus} SKUs`}
              icon={DollarSign}
              highlight
            />
            <KpiCard
              title="Available Sellable Stock"
              value={formatNumber(data.available_inventory, 0)}
              subtitle={`${formatNumber(data.in_transit_stock, 0)} units currently in transit`}
              icon={Boxes}
            />
            <KpiCard
              title="Monthly Procurement"
              value={formatCurrency(data.monthly_procurement_value)}
              subtitle={`${data.pending_purchase_orders} active POs · ${data.pending_grns} draft GRNs`}
              icon={TrendingUp}
            />
            <KpiCard
              title="30-Day Stock Movement"
              value={formatNumber(data.stock_movement_volume, 0)}
              subtitle={`${data.pending_stock_transfers} active inter-branch transfers`}
              icon={ArrowLeftRight}
            />
          </div>

          <div className="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-4">
            <Link to="/inventory/stock?low_stock=true" className="block min-w-0">
              <KpiCard
                title="Low-Stock Products"
                value={data.low_stock_products}
                subtitle="At or below reorder point"
                icon={Package}
                tone={data.low_stock_products > 0 ? 'warning' : 'default'}
              />
            </Link>
            <Link to="/inventory/expiry" className="block">
              <KpiCard
                title="Near-Expiry Batches (30d)"
                value={data.near_expiry_products}
                subtitle="Prioritize FEFO dispatch"
                icon={AlertTriangle}
                tone={data.near_expiry_products > 0 ? 'warning' : 'default'}
              />
            </Link>
            <Link to="/inventory/expiry" className="block">
              <KpiCard
                title="Expired Batches"
                value={data.expired_inventory}
                subtitle="Blocked from normal allocation"
                icon={AlertTriangle}
                tone={data.expired_inventory > 0 ? 'danger' : 'success'}
              />
            </Link>
            <Link to="/transfers/in-transit" className="block">
              <KpiCard
                title="In-Transit Stock"
                value={formatNumber(data.in_transit_stock, 0)}
                subtitle={`${data.pending_stock_transfers} pending transfers`}
                icon={Truck}
              />
            </Link>
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle>Inventory Valuation by Branch</CardTitle>
                <CardDescription>Total capital deployed across authorized regional warehouses</CardDescription>
              </CardHeader>
              <CardContent className="h-64 sm:h-72">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={branchChart} margin={isMobile ? { top: 8, right: 8, left: -8, bottom: 16 } : { top: 8, right: 12, left: 0, bottom: 8 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                    <XAxis
                      dataKey="name"
                      interval={0}
                      angle={isMobile ? -20 : 0}
                      textAnchor={isMobile ? 'end' : 'middle'}
                      height={isMobile ? 48 : 30}
                      tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }}
                      tickFormatter={(v: string) => (isMobile && v.length > 13 ? `${v.slice(0, 12)}…` : v)}
                    />
                    <YAxis width={isMobile ? 44 : 56} tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} tickFormatter={(v) => `${currSym}${Math.round(v / 1000)}k`} />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val: number) => formatCurrency(val)} />
                    <Bar dataKey="value" name="Stock Value" fill={primaryBar} radius={[4, 4, 0, 0]} isAnimationActive={!reducedMotion} />
                  </BarChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Stock Movement Velocity (14 Days)</CardTitle>
                <CardDescription>Daily ledger-verified receipts, issues, and inter-branch transfers</CardDescription>
              </CardHeader>
              <CardContent className="h-64 sm:h-72">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={movementChart} margin={isMobile ? { top: 8, right: 8, left: -12, bottom: 8 } : { top: 8, right: 12, left: 0, bottom: 8 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                    <XAxis dataKey="date" minTickGap={isMobile ? 16 : 8} tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} />
                    <YAxis width={isMobile ? 36 : 48} tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} />
                    <Tooltip contentStyle={tooltipStyle} />
                    <Area type="monotone" dataKey="Inbound" stroke={primaryBar} fill={primaryBar} fillOpacity={0.22} isAnimationActive={!reducedMotion} />
                    <Area type="monotone" dataKey="Outbound" stroke={secondaryBar} fill={secondaryBar} fillOpacity={0.22} isAnimationActive={!reducedMotion} />
                    <Area type="monotone" dataKey="Transfer" stroke={transferLine} fill={transferLine} fillOpacity={0.16} isAnimationActive={!reducedMotion} />
                  </AreaChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Inventory Distribution by Category</CardTitle>
                <CardDescription>Valuation share across product categories</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col sm:flex-row sm:h-72 items-center gap-4">
                <div className="w-full h-56 sm:h-full flex-1 min-w-0">
                  <ResponsiveContainer width="100%" height="100%">
                    <PieChart>
                      <Pie
                        data={categoryChart}
                        dataKey="value"
                        nameKey="name"
                        cx="50%"
                        cy="50%"
                        innerRadius={isMobile ? 46 : 56}
                        outerRadius={isMobile ? 78 : 92}
                        paddingAngle={2}
                        isAnimationActive={!reducedMotion}
                      >
                        {categoryChart.map((_, i) => (
                          <Cell key={i} fill={chartColors[i % chartColors.length]} />
                        ))}
                      </Pie>
                      <Tooltip contentStyle={tooltipStyle} formatter={(val: number) => formatCurrency(val)} />
                    </PieChart>
                  </ResponsiveContainer>
                </div>
                <div className="w-full sm:w-48 grid grid-cols-1 gap-1.5 sm:space-y-1 text-xs shrink-0">
                  {categoryChart.map((c, i) => (
                    <div key={c.name} className="flex items-center justify-between gap-2 min-w-0">
                      <span className="flex items-center gap-1.5 min-w-0">
                        <span className="h-2.5 w-2.5 rounded-sm shrink-0" style={{ backgroundColor: chartColors[i % chartColors.length] }} />
                        <span className="truncate">{c.name}</span>
                      </span>
                      <span className="font-mono tabular-nums text-muted-foreground shrink-0">{formatCurrency(c.value)}</span>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Monthly Purchase Order Spend</CardTitle>
                <CardDescription>Approved and active procurement commitments</CardDescription>
              </CardHeader>
              <CardContent className="h-64 sm:h-72">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={purchaseChart} margin={isMobile ? { top: 8, right: 8, left: -8, bottom: 8 } : { top: 8, right: 12, left: 0, bottom: 8 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                    <XAxis dataKey="month" tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} />
                    <YAxis width={isMobile ? 44 : 56} tick={{ fontSize: isMobile ? 10 : 11, fill: tickColor }} tickFormatter={(v) => `${currSym}${Math.round(v / 1000)}k`} />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val: number) => formatCurrency(val)} />
                    <Bar dataKey="Value" name="PO Value" fill={secondaryBar} radius={[4, 4, 0, 0]} isAnimationActive={!reducedMotion} />
                  </BarChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
          </div>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-sm">
                <FileCheck2 className="h-4 w-4 text-gold" /> Operational Quick Actions
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" asChild><Link to="/inventory/stock">View Live Stock</Link></Button>
              <Button variant="outline" size="sm" asChild><Link to="/inventory/ledger">Inspect Immutable Ledger</Link></Button>
              <Button variant="outline" size="sm" asChild><Link to="/procurement/grns">Receive Purchase Order (GRN)</Link></Button>
              <Button variant="outline" size="sm" asChild><Link to="/transfers/new">Initiate Branch Transfer</Link></Button>
              <Button variant="outline" size="sm" asChild><Link to="/reports/reconciliation">Verify Ledger Reconciliation</Link></Button>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
