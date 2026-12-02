import React from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { AuthProvider, useAuth } from '@/contexts/AuthContext';
import { AppProvider } from '@/contexts/AppContext';
import { AppLayout } from '@/components/layout/AppLayout';
import { LoginPage } from '@/pages/LoginPage';
import { DashboardPage } from '@/pages/DashboardPage';
import { AnalyticsPage } from '@/pages/AnalyticsPage';
import { ProductsPage } from '@/pages/ProductsPage';
import { ProductDetailPage } from '@/pages/ProductDetailPage';
import { CurrentStockPage } from '@/pages/CurrentStockPage';
import { StockLedgerPage } from '@/pages/StockLedgerPage';
import { BatchDetailPage, BatchesPage } from '@/pages/BatchesPage';
import { ExpiryManagementPage } from '@/pages/ExpiryManagementPage';
import { AdjustmentsPage } from '@/pages/AdjustmentsPage';
import { StockCountDetailPage, StockCountsPage } from '@/pages/StockCountsPage';
import { SupplierDetailPage, SuppliersPage } from '@/pages/SuppliersPage';
import { PurchaseOrderDetailPage, PurchaseOrdersPage } from '@/pages/PurchaseOrdersPage';
import { GRNDetailPage, GRNsPage } from '@/pages/GRNsPage';
import { ReordersPage } from '@/pages/ReordersPage';
import { CreateTransferPage, TransferDetailPage, TransfersPage } from '@/pages/TransfersPage';
import { BranchDetailPage, BranchesPage, StorageLocationsPage, WarehousesPage } from '@/pages/OrganizationPages';
import { ReconciliationPage, ReportsPage } from '@/pages/ReportsPage';
import { AuditLogsPage, OrganizationSettingsPage, RolesPage, UsersPage } from '@/pages/AdminPages';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      retry: 1,
    },
  },
});

function ProtectedRoute({ children, permission }: { children: React.ReactNode; permission?: string }) {
  const { user, loading, hasPermission } = useAuth();
  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background text-sm text-muted-foreground">
        Initializing secure session...
      </div>
    );
  }
  if (!user) return <Navigate to="/login" replace />;
  if (permission && !hasPermission(permission)) {
    return (
      <div className="p-8 text-center">
        <h2 className="text-lg font-semibold">Access Restricted</h2>
        <p className="text-sm text-muted-foreground mt-1">
          Your role does not include permission <code className="font-mono">{permission}</code>.
        </p>
      </div>
    );
  }
  return <>{children}</>;
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <AppProvider>
        <AuthProvider>
          <BrowserRouter>
            <Routes>
              <Route path="/login" element={<LoginPage />} />
              <Route
                element={
                  <ProtectedRoute>
                    <AppLayout />
                  </ProtectedRoute>
                }
              >
                <Route path="/" element={<ProtectedRoute permission="dashboard:read"><DashboardPage /></ProtectedRoute>} />
                <Route path="/analytics" element={<ProtectedRoute permission="dashboard:read"><AnalyticsPage /></ProtectedRoute>} />

                <Route path="/products" element={<ProtectedRoute permission="products:read"><ProductsPage /></ProtectedRoute>} />
                <Route path="/products/:id" element={<ProtectedRoute permission="products:read"><ProductDetailPage /></ProtectedRoute>} />
                <Route path="/inventory/stock" element={<ProtectedRoute permission="inventory:read"><CurrentStockPage /></ProtectedRoute>} />
                <Route path="/inventory/ledger" element={<ProtectedRoute permission="ledger:read"><StockLedgerPage /></ProtectedRoute>} />
                <Route path="/inventory/batches" element={<ProtectedRoute permission="batches:read"><BatchesPage /></ProtectedRoute>} />
                <Route path="/inventory/batches/:id" element={<ProtectedRoute permission="batches:read"><BatchDetailPage /></ProtectedRoute>} />
                <Route path="/inventory/expiry" element={<ProtectedRoute permission="batches:read"><ExpiryManagementPage /></ProtectedRoute>} />
                <Route path="/inventory/adjustments" element={<ProtectedRoute permission="inventory:read"><AdjustmentsPage /></ProtectedRoute>} />
                <Route path="/inventory/counts" element={<ProtectedRoute permission="counts:read"><StockCountsPage /></ProtectedRoute>} />
                <Route path="/inventory/counts/:id" element={<ProtectedRoute permission="counts:read"><StockCountDetailPage /></ProtectedRoute>} />

                <Route path="/procurement/purchase-orders" element={<ProtectedRoute permission="po:read"><PurchaseOrdersPage /></ProtectedRoute>} />
                <Route path="/procurement/purchase-orders/:id" element={<ProtectedRoute permission="po:read"><PurchaseOrderDetailPage /></ProtectedRoute>} />
                <Route path="/procurement/grns" element={<ProtectedRoute permission="grn:read"><GRNsPage /></ProtectedRoute>} />
                <Route path="/procurement/grns/:id" element={<ProtectedRoute permission="grn:read"><GRNDetailPage /></ProtectedRoute>} />
                <Route path="/procurement/suppliers" element={<ProtectedRoute permission="suppliers:read"><SuppliersPage /></ProtectedRoute>} />
                <Route path="/procurement/suppliers/:id" element={<ProtectedRoute permission="suppliers:read"><SupplierDetailPage /></ProtectedRoute>} />
                <Route path="/procurement/reorders" element={<ProtectedRoute permission="reorders:read"><ReordersPage /></ProtectedRoute>} />

                <Route path="/transfers" element={<ProtectedRoute permission="transfers:read"><TransfersPage /></ProtectedRoute>} />
                <Route path="/transfers/new" element={<ProtectedRoute permission="transfers:write"><CreateTransferPage /></ProtectedRoute>} />
                <Route path="/transfers/in-transit" element={<ProtectedRoute permission="transfers:read"><TransfersPage inTransitOnly /></ProtectedRoute>} />
                <Route path="/transfers/:id" element={<ProtectedRoute permission="transfers:read"><TransferDetailPage /></ProtectedRoute>} />

                <Route path="/organization/branches" element={<ProtectedRoute permission="branches:read"><BranchesPage /></ProtectedRoute>} />
                <Route path="/organization/branches/:id" element={<ProtectedRoute permission="branches:read"><BranchDetailPage /></ProtectedRoute>} />
                <Route path="/organization/warehouses" element={<ProtectedRoute permission="warehouses:read"><WarehousesPage /></ProtectedRoute>} />
                <Route path="/organization/locations" element={<ProtectedRoute permission="warehouses:read"><StorageLocationsPage /></ProtectedRoute>} />

                <Route path="/reports/inventory" element={<ProtectedRoute permission="reports:read"><ReportsPage section="inventory" /></ProtectedRoute>} />
                <Route path="/reports/procurement" element={<ProtectedRoute permission="reports:read"><ReportsPage section="procurement" /></ProtectedRoute>} />
                <Route path="/reports/transfers" element={<ProtectedRoute permission="reports:read"><ReportsPage section="transfers" /></ProtectedRoute>} />
                <Route path="/reports/expiry" element={<ProtectedRoute permission="reports:read"><ReportsPage section="expiry" /></ProtectedRoute>} />
                <Route path="/reports/valuation" element={<ProtectedRoute permission="reports:read"><ReportsPage section="valuation" /></ProtectedRoute>} />
                <Route path="/reports/reconciliation" element={<ProtectedRoute permission="inventory:reconcile"><ReconciliationPage /></ProtectedRoute>} />

                <Route path="/admin/users" element={<ProtectedRoute permission="admin:users"><UsersPage /></ProtectedRoute>} />
                <Route path="/admin/roles" element={<ProtectedRoute permission="admin:roles"><RolesPage /></ProtectedRoute>} />
                <Route path="/admin/audit-logs" element={<ProtectedRoute permission="admin:audit"><AuditLogsPage /></ProtectedRoute>} />
                <Route path="/admin/settings" element={<ProtectedRoute permission="org:read"><OrganizationSettingsPage /></ProtectedRoute>} />
              </Route>
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </BrowserRouter>
        </AuthProvider>
      </AppProvider>
    </QueryClientProvider>
  );
}

export default App;
