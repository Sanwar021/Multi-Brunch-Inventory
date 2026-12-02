import React, { useEffect, useState } from 'react';
import { Link, NavLink, Outlet, useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  Activity,
  AlertTriangle,
  ArrowLeftRight,
  BarChart3,
  Boxes,
  Building2,
  ClipboardCheck,
  ClipboardList,
  FileBarChart2,
  FileCheck2,
  KeyRound,
  Layers,
  LayoutDashboard,
  LogOut,
  MapPin,
  Menu,
  Moon,
  Package,
  PackageCheck,
  Scale,
  Search,
  Settings,
  Shield,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Truck,
  Users,
  Warehouse as WarehouseIcon,
  X,
} from 'lucide-react';
import { apiRequest } from '@/lib/api';
import { useAuth } from '@/contexts/AuthContext';
import { useApp } from '@/contexts/AppContext';
import type { Branch, Organization } from '@/types/api';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input, SelectField } from '@/components/ui/input';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

interface NavItem {
  label: string;
  to: string;
  icon: React.ComponentType<{ className?: string }>;
  permission?: string;
}

interface NavGroup {
  title: string;
  items: NavItem[];
}

const NAV_GROUPS: NavGroup[] = [
  {
    title: 'Overview',
    items: [
      { label: 'Dashboard', to: '/', icon: LayoutDashboard, permission: 'dashboard:read' },
      { label: 'Analytics', to: '/analytics', icon: BarChart3, permission: 'dashboard:read' },
    ],
  },
  {
    title: 'Inventory',
    items: [
      { label: 'All Products', to: '/products', icon: Package, permission: 'products:read' },
      { label: 'Current Stock', to: '/inventory/stock', icon: Boxes, permission: 'inventory:read' },
      { label: 'Stock Ledger', to: '/inventory/ledger', icon: Layers, permission: 'ledger:read' },
      { label: 'Batches', to: '/inventory/batches', icon: PackageCheck, permission: 'batches:read' },
      { label: 'Expiry Management', to: '/inventory/expiry', icon: AlertTriangle, permission: 'batches:read' },
      { label: 'Stock Adjustments', to: '/inventory/adjustments', icon: SlidersHorizontal, permission: 'inventory:read' },
      { label: 'Physical Stock Count', to: '/inventory/counts', icon: ClipboardCheck, permission: 'counts:read' },
    ],
  },
  {
    title: 'Procurement',
    items: [
      { label: 'Purchase Orders', to: '/procurement/purchase-orders', icon: ClipboardList, permission: 'po:read' },
      { label: 'Goods Received Notes', to: '/procurement/grns', icon: FileCheck2, permission: 'grn:read' },
      { label: 'Suppliers', to: '/procurement/suppliers', icon: Truck, permission: 'suppliers:read' },
      { label: 'Reorder Suggestions', to: '/procurement/reorders', icon: Sparkles, permission: 'reorders:read' },
    ],
  },
  {
    title: 'Transfers',
    items: [
      { label: 'All Transfers', to: '/transfers', icon: ArrowLeftRight, permission: 'transfers:read' },
      { label: 'Create Transfer', to: '/transfers/new', icon: ArrowLeftRight, permission: 'transfers:write' },
      { label: 'In-Transit Inventory', to: '/transfers/in-transit', icon: Truck, permission: 'transfers:read' },
    ],
  },
  {
    title: 'Organization',
    items: [
      { label: 'Branches', to: '/organization/branches', icon: Building2, permission: 'branches:read' },
      { label: 'Warehouses', to: '/organization/warehouses', icon: WarehouseIcon, permission: 'warehouses:read' },
      { label: 'Storage Locations', to: '/organization/locations', icon: MapPin, permission: 'warehouses:read' },
    ],
  },
  {
    title: 'Reports',
    items: [
      { label: 'Inventory Reports', to: '/reports/inventory', icon: FileBarChart2, permission: 'reports:read' },
      { label: 'Procurement Reports', to: '/reports/procurement', icon: FileBarChart2, permission: 'reports:read' },
      { label: 'Transfer Reports', to: '/reports/transfers', icon: FileBarChart2, permission: 'reports:read' },
      { label: 'Expiry Reports', to: '/reports/expiry', icon: FileBarChart2, permission: 'reports:read' },
      { label: 'Valuation Reports', to: '/reports/valuation', icon: FileBarChart2, permission: 'reports:read' },
      { label: 'Ledger Reconciliation', to: '/reports/reconciliation', icon: Scale, permission: 'inventory:reconcile' },
    ],
  },
  {
    title: 'Administration',
    items: [
      { label: 'Users', to: '/admin/users', icon: Users, permission: 'admin:users' },
      { label: 'Roles & Permissions', to: '/admin/roles', icon: Shield, permission: 'admin:roles' },
      { label: 'Audit Logs', to: '/admin/audit-logs', icon: Activity, permission: 'admin:audit' },
      { label: 'Organization Settings', to: '/admin/settings', icon: Settings, permission: 'org:read' },
    ],
  },
];

export function AppLayout() {
  const { user, logout, hasPermission } = useAuth();
  const { darkMode, toggleDarkMode, selectedBranchId, setSelectedBranchId, setCurrency, notify } = useApp();
  const navigate = useNavigate();
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [globalSearch, setGlobalSearch] = useState('');
  const [pwModalOpen, setPwModalOpen] = useState(false);
  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [pwSaving, setPwSaving] = useState(false);

  const { data: orgData } = useQuery({
    queryKey: ['organization-currency'],
    queryFn: () => apiRequest<Organization>('/organization'),
    enabled: !!user,
  });

  useEffect(() => {
    if (orgData?.base_currency) {
      setCurrency(orgData.base_currency);
    }
  }, [orgData, setCurrency]);

  const { data: branches = [] } = useQuery({
    queryKey: ['branches', 'active'],
    queryFn: () => apiRequest<Branch[]>('/branches'),
    enabled: !!user,
  });

  const handleGlobalSearch = (e: React.FormEvent) => {
    e.preventDefault();
    const q = globalSearch.trim();
    if (!q) return;
    if (q.toUpperCase().startsWith('PO-')) navigate(`/procurement/purchase-orders?search=${encodeURIComponent(q)}`);
    else if (q.toUpperCase().startsWith('GRN-')) navigate(`/procurement/grns?search=${encodeURIComponent(q)}`);
    else if (q.toUpperCase().startsWith('TRF-')) navigate(`/transfers?search=${encodeURIComponent(q)}`);
    else if (q.toUpperCase().startsWith('TXN-')) navigate(`/inventory/ledger?search=${encodeURIComponent(q)}`);
    else navigate(`/products?search=${encodeURIComponent(q)}`);
  };

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwSaving(true);
    try {
      await apiRequest('/auth/change-password', {
        method: 'POST',
        body: { current_password: curPw, new_password: newPw },
      });
      notify('success', 'Password updated', 'Your password has been updated cleanly.');
      setPwModalOpen(false);
      setCurPw('');
      setNewPw('');
    } catch (err) {
      notify('error', 'Update failed', err instanceof Error ? err.message : 'Unable to change password');
    } finally {
      setPwSaving(false);
    }
  };

  const renderNav = (onClickItem?: () => void) => (
    <div className="flex-1 overflow-y-auto px-3 py-4 space-y-5">
      {NAV_GROUPS.map((group) => {
        const visible = group.items.filter((it) => !it.permission || hasPermission(it.permission));
        if (visible.length === 0) return null;
        return (
          <div key={group.title}>
            <p className="px-3 mb-1.5 text-[10px] font-semibold uppercase tracking-[0.14em] text-muted-foreground/80 dark:text-[#827B73]">
              {group.title}
            </p>
            <div className="space-y-0.5">
              {visible.map((it) => (
                <NavLink
                  key={it.to}
                  to={it.to}
                  end={it.to === '/'}
                  onClick={onClickItem}
                  className={({ isActive }) =>
                    cn(
                      'group flex items-center gap-2.5 rounded-md px-3 py-2 text-[13px] font-medium transition-all relative',
                      isActive
                        ? 'bg-primary text-primary-foreground shadow-subtle dark:bg-[#29211C] dark:text-[#F1EEE9] dark:shadow-none'
                        : 'text-foreground/75 hover:bg-secondary hover:text-foreground dark:text-[#B7B0A8] dark:hover:bg-[#242220] dark:hover:text-[#F1EEE9]',
                    )
                  }
                >
                  {({ isActive }) => (
                    <>
                      {isActive && <span className="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-gold dark:bg-[#D47A45]" />}
                      <it.icon className={cn('h-4 w-4 shrink-0', isActive ? 'text-gold dark:text-[#E39160]' : 'text-muted-foreground group-hover:text-foreground dark:text-[#938C84] dark:group-hover:text-[#F1EEE9]')} />
                      <span className="truncate">{it.label}</span>
                    </>
                  )}
                </NavLink>
              ))}
            </div>
          </div>
        );
      })}
    </div>
  );

  return (
    <div className="min-h-screen flex bg-background text-foreground">
      {/* Desktop Sidebar */}
      <aside className="hidden lg:flex lg:w-64 lg:flex-col lg:fixed lg:inset-y-0 border-r bg-card dark:bg-[#151515] dark:border-[#292725] no-print">
        <div className="h-16 flex items-center gap-3 px-5 border-b dark:border-[#292725]">
          <div className="h-8 w-8 rounded-md bg-primary flex items-center justify-center border border-gold/40 shadow-subtle dark:bg-[#29211C] dark:border-[#63402D]">
            <span className="text-sm font-bold tracking-wider text-gold dark:text-[#E39160]">A</span>
          </div>
          <div className="min-w-0">
            <Link to="/" className="font-semibold text-sm tracking-tight block truncate dark:text-[#F1EEE9]">
              ATLAS ENTERPRISE
            </Link>
            <p className="text-[10px] uppercase tracking-widest text-muted-foreground dark:text-[#827B73]">Inventory &amp; Procurement</p>
          </div>
        </div>
        {renderNav()}
        <div className="p-3 border-t bg-secondary/30 text-xs dark:border-[#292725] dark:bg-[#151515]">
          <p className="font-medium truncate dark:text-[#E5E0DA]">{user?.full_name}</p>
          <p className="text-muted-foreground truncate dark:text-[#827B73]">{user?.roles.map((r) => r.name).join(', ')}</p>
        </div>
      </aside>

      {/* Mobile Drawer */}
      {sidebarOpen && (
        <div className="fixed inset-0 z-50 lg:hidden flex no-print">
          <div className="fixed inset-0 bg-black/45" onClick={() => setSidebarOpen(false)} />
          <aside className="relative w-72 max-w-[85vw] bg-card border-r flex flex-col z-10 dark:bg-[#151515] dark:border-[#292725]">
            <div className="h-16 flex items-center justify-between px-4 border-b dark:border-[#292725]">
              <span className="font-semibold text-sm tracking-tight dark:text-[#F1EEE9]">ATLAS ENTERPRISE</span>
              <Button variant="ghost" size="icon" onClick={() => setSidebarOpen(false)}>
                <X className="h-4 w-4" />
              </Button>
            </div>
            {renderNav(() => setSidebarOpen(false))}
          </aside>
        </div>
      )}

      {/* Main Content Shell */}
      <div className="flex-1 lg:pl-64 flex flex-col min-w-0">
        <header className="sticky top-0 z-30 h-16 border-b bg-card/90 backdrop-blur-sm px-4 sm:px-6 flex items-center justify-between gap-3 dark:bg-[#151515]/95 dark:border-[#292725] no-print">
          <div className="flex items-center gap-3 flex-1 min-w-0">
            <Button variant="ghost" size="icon" className="lg:hidden shrink-0" onClick={() => setSidebarOpen(true)}>
              <Menu className="h-5 w-5" />
            </Button>

            <form onSubmit={handleGlobalSearch} className="relative hidden sm:block w-full max-w-sm">
              <Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground dark:text-[#AAA39B]" />
              <Input
                value={globalSearch}
                onChange={(e) => setGlobalSearch(e.target.value)}
                placeholder="Search SKU, PO-#, GRN-#, TRF-#, TXN-#..."
                className="pl-9 bg-background/80 h-9 dark:bg-[#1B1B1B] dark:text-[#E5E0DA] dark:border-[#34312E] dark:placeholder:text-[#827B73] dark:focus-visible:border-[#D47A45]"
              />
            </form>
          </div>

          <div className="flex items-center gap-2 sm:gap-3">
            <div className="w-44 sm:w-56">
              <SelectField
                aria-label="Global branch filter"
                value={selectedBranchId}
                onChange={(e) => setSelectedBranchId(e.target.value)}
                className="h-9 text-xs font-medium"
              >
                <option value="">
                  {user?.all_branches_access ? 'All Organization Branches' : 'All Authorized Branches'}
                </option>
                {branches.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.code} — {b.name}
                  </option>
                ))}
              </SelectField>
            </div>

            <Button variant="outline" size="icon" onClick={toggleDarkMode} title="Toggle theme">
              {darkMode ? <Sun className="h-4 w-4 text-[#E39160]" /> : <Moon className="h-4 w-4" />}
            </Button>

            <Button variant="outline" size="sm" onClick={() => setPwModalOpen(true)} title="Change password" className="hidden md:inline-flex">
              <KeyRound className="h-3.5 w-3.5" />
            </Button>

            <Button variant="outline" size="sm" onClick={() => void logout()} title="Sign out">
              <LogOut className="h-3.5 w-3.5" />
              <span className="hidden sm:inline">Sign Out</span>
            </Button>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6 lg:p-8 max-w-[1600px] w-full mx-auto">
          <Outlet />
        </main>
      </div>

      <Dialog open={pwModalOpen} onOpenChange={setPwModalOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Change Account Password</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleChangePassword} className="space-y-4">
            <div className="space-y-1.5">
              <label className="text-xs font-medium">Current Password</label>
              <Input type="password" required value={curPw} onChange={(e) => setCurPw(e.target.value)} />
            </div>
            <div className="space-y-1.5">
              <label className="text-xs font-medium">New Password (min 8 chars)</label>
              <Input type="password" required minLength={8} value={newPw} onChange={(e) => setNewPw(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setPwModalOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={pwSaving}>
                {pwSaving ? 'Updating...' : 'Update Password'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
