import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { Lock, ShieldCheck } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input, Label } from '@/components/ui/input';

const loginSchema = z.object({
  email: z.string().email('Enter a valid corporate email'),
  password: z.string().min(1, 'Password is required'),
});

type LoginForm = z.infer<typeof loginSchema>;

const DEMO_ACCOUNTS = [
  { label: 'Super Admin', email: 'superadmin@atlas-demo.io', scope: 'All Branches' },
  { label: 'Org Admin', email: 'admin@atlas-demo.io', scope: 'All Branches' },
  { label: 'Leaf & Proc Mgr', email: 'procurement@atlas-demo.io', scope: 'All Branches' },
  { label: 'Dhaka Plant Mgr', email: 'branch.dhk@atlas-demo.io', scope: 'DHK-HQ Only' },
  { label: 'Inventory Mgr', email: 'inventory@atlas-demo.io', scope: 'DHK + CTG' },
  { label: 'Chattogram Staff', email: 'staff.ctg@atlas-demo.io', scope: 'CTG-HUB Only' },
  { label: 'Excise Auditor', email: 'auditor@atlas-demo.io', scope: 'Read-Only' },
];

export function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [errorMsg, setErrorMsg] = useState('');

  const {
    register,
    handleSubmit,
    setValue,
    formState: { errors, isSubmitting },
  } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: '', password: '' },
  });

  const onSubmit = async (data: LoginForm) => {
    setErrorMsg('');
    try {
      await login(data.email, data.password);
      navigate('/', { replace: true });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Authentication failed');
    }
  };

  const fillDemo = (email: string) => {
    setValue('email', email, { shouldValidate: true });
    setValue('password', 'AtlasDemo@2026', { shouldValidate: true });
  };

  return (
    <div className="min-h-screen bg-background flex items-center justify-center p-3 sm:p-6 lg:p-8">
      <div className="w-full max-w-4xl grid gap-5 sm:gap-6 lg:grid-cols-5 items-stretch">
        <div className="lg:col-span-2 rounded-xl bg-primary text-primary-foreground p-5 sm:p-7 flex flex-col justify-between border border-gold/30 shadow-elevated dark:bg-[#151515] dark:text-[#F1EEE9] dark:border-[#34312E] min-w-0">
          <div>
            <div className="flex items-center gap-3">
              <div className="h-10 w-10 shrink-0 rounded-md bg-white/10 border border-gold/50 flex items-center justify-center dark:bg-[#29211C] dark:border-[#63402D]">
                <span className="text-lg font-bold text-gold dark:text-[#E39160]">A</span>
              </div>
              <div className="min-w-0">
                <p className="font-semibold tracking-wider text-sm truncate">ATLAS ENTERPRISE</p>
                <p className="text-[11px] text-primary-foreground/70 uppercase tracking-widest dark:text-[#AAA39B] truncate">Inventory &amp; Procurement</p>
              </div>
            </div>

            <h1 className="mt-6 sm:mt-8 text-[clamp(1.25rem,1.05rem+1vw,1.5rem)] font-semibold tracking-tight leading-snug">
              Auditable multi-branch stock precision.
            </h1>
            <p className="mt-3 text-sm text-primary-foreground/80 leading-relaxed dark:text-[#B7B0A8]">
              Centralized procurement, batch &amp; expiry control, inter-branch logistics, and an immutable double-checked ledger under strict PostgreSQL consistency.
            </p>
          </div>

          <div className="mt-8 pt-5 border-t border-white/15 flex items-center gap-2.5 text-xs text-primary-foreground/80 dark:border-[#292725] dark:text-[#AAA39B]">
            <ShieldCheck className="h-4 w-4 text-gold shrink-0 dark:text-[#D47A45]" />
            <span>Role-based &amp; branch-isolated access control enforced at every API boundary.</span>
          </div>
        </div>

        <Card className="lg:col-span-3 shadow-elevated">
          <CardHeader className="pb-4">
            <CardTitle className="text-xl flex items-center gap-2">
              <Lock className="h-4 w-4 text-gold" /> Sign In to Workspace
            </CardTitle>
            <CardDescription>Enter your organization credentials to access authorized branches.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-6">
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              {errorMsg && (
                <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive font-medium">
                  {errorMsg}
                </div>
              )}
              <div className="space-y-1.5">
                <Label htmlFor="email">Work Email</Label>
                <Input id="email" type="email" placeholder="name@company.com" {...register('email')} />
                {errors.email && <p className="text-xs text-destructive">{errors.email.message}</p>}
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="password">Password</Label>
                <Input id="password" type="password" placeholder="••••••••" {...register('password')} />
                {errors.password && <p className="text-xs text-destructive">{errors.password.message}</p>}
              </div>
              <Button type="submit" className="w-full" disabled={isSubmitting}>
                {isSubmitting ? 'Authenticating...' : 'Sign In'}
              </Button>
            </form>

            <div className="pt-4 border-t">
              <div className="flex items-center justify-between mb-2.5">
                <p className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  Sample Demo Accounts (Password: <code className="font-mono text-foreground">AtlasDemo@2026</code>)
                </p>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 sm:gap-1.5">
                {DEMO_ACCOUNTS.map((acc) => (
                  <button
                    key={acc.email}
                    type="button"
                    onClick={() => fillDemo(acc.email)}
                    className="min-h-[44px] sm:min-h-0 text-left rounded-md border bg-secondary/40 hover:bg-secondary px-3 py-2 sm:px-2.5 sm:py-1.5 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring min-w-0"
                  >
                    <div className="flex items-center justify-between gap-2 min-w-0">
                      <span className="text-xs font-semibold truncate">{acc.label}</span>
                      <span className="text-[10px] text-muted-foreground shrink-0">{acc.scope}</span>
                    </div>
                    <p className="text-[11px] font-mono text-muted-foreground truncate">{acc.email}</p>
                  </button>
                ))}
              </div>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
