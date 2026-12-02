import * as React from 'react';
import { Slot } from '@radix-ui/react-slot';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const buttonVariants = cva(
  'inline-flex max-w-full items-center justify-center gap-2 whitespace-normal text-center leading-tight sm:whitespace-nowrap rounded-md text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50 [&>svg]:shrink-0',
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground shadow-subtle hover:bg-primary/90 dark:bg-[#D47A45] dark:text-[#171311] dark:hover:bg-[#E39160] dark:active:bg-[#AD6036]',
        destructive: 'bg-destructive text-destructive-foreground shadow-subtle hover:bg-destructive/90 dark:bg-[#C77C70] dark:text-[#171311] dark:hover:bg-[#d68c80]',
        outline: 'border border-input bg-card hover:bg-accent hover:text-accent-foreground dark:bg-[#292725] dark:text-[#F1EEE9] dark:border-[#403A35] dark:hover:bg-[#34312E]',
        secondary: 'bg-secondary text-secondary-foreground hover:bg-secondary/80 dark:bg-[#292725] dark:text-[#F1EEE9] dark:border dark:border-[#403A35] dark:hover:bg-[#34312E]',
        ghost: 'hover:bg-accent hover:text-accent-foreground dark:text-[#C3BBB2] dark:hover:bg-[#242220] dark:hover:text-[#F1EEE9]',
        gold: 'border border-gold/40 bg-gold-muted text-foreground hover:bg-gold/20 dark:border-[#63402D] dark:bg-[#34251E] dark:text-[#E39160] dark:hover:bg-[#463127]',
        link: 'text-primary underline-offset-4 hover:underline dark:text-[#E39160]',
      },
      size: {
        default: 'min-h-[44px] sm:min-h-0 h-11 sm:h-9 px-4 py-2',
        sm: 'min-h-[44px] sm:min-h-0 h-11 sm:h-8 rounded-md px-3 text-xs',
        lg: 'min-h-[44px] sm:min-h-0 h-11 sm:h-10 rounded-md px-6',
        icon: 'min-h-[44px] min-w-[44px] sm:min-h-0 sm:min-w-0 h-11 w-11 sm:h-9 sm:w-9',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : 'button';
    return <Comp className={cn(buttonVariants({ variant, size, className }))} ref={ref} {...props} />;
  },
);
Button.displayName = 'Button';
