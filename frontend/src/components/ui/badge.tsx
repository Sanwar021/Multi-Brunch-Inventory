import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const badgeVariants = cva(
  'inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-medium tracking-wide transition-colors',
  {
    variants: {
      variant: {
        default: 'border-primary/20 bg-primary/10 text-primary dark:border-[#39424B] dark:bg-[#22262A] dark:text-[#8C9EAD]',
        secondary: 'border-border bg-secondary text-secondary-foreground dark:border-[#34312E] dark:bg-[#242220] dark:text-[#AAA39B]',
        gold: 'border-gold/40 bg-gold-muted text-amber-900 dark:border-[#63402D] dark:bg-[#34251E] dark:text-[#E39160]',
        success: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-800 dark:border-[#364434] dark:bg-[#1E261D] dark:text-[#91A58D]',
        warning: 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:border-[#543F29] dark:bg-[#2D2318] dark:text-[#D39B63]',
        danger: 'border-destructive/30 bg-destructive/10 text-destructive dark:border-[#533530] dark:bg-[#2C1E1C] dark:text-[#C77C70]',
        outline: 'border-border text-muted-foreground dark:border-[#34312E] dark:text-[#98928A]',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  },
);

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement>, VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
