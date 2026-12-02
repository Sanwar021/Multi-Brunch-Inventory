import * as React from 'react';
import { cn } from '@/lib/utils';

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, type, ...props }, ref) => (
    <input
      type={type}
      className={cn(
        'flex h-9 w-full rounded-md border border-input bg-background px-3 py-1.5 text-sm shadow-subtle transition-colors file:border-0 file:bg-transparent file:text-sm file:font-medium placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 dark:bg-[#191919] dark:text-[#F1EEE9] dark:border-[#34312E] dark:placeholder:text-[#827B73] dark:focus-visible:border-[#D47A45] dark:focus-visible:ring-[#D47A45]/25',
        className,
      )}
      ref={ref}
      {...props}
    />
  ),
);
Input.displayName = 'Input';

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <textarea
      className={cn(
        'flex min-h-[76px] w-full rounded-md border border-input bg-background px-3 py-2 text-sm shadow-subtle placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 dark:bg-[#191919] dark:text-[#F1EEE9] dark:border-[#34312E] dark:placeholder:text-[#827B73] dark:focus-visible:border-[#D47A45] dark:focus-visible:ring-[#D47A45]/25',
        className,
      )}
      ref={ref}
      {...props}
    />
  ),
);
Textarea.displayName = 'Textarea';

export const SelectField = React.forwardRef<HTMLSelectElement, React.SelectHTMLAttributes<HTMLSelectElement>>(
  ({ className, children, ...props }, ref) => (
    <select
      className={cn(
        'flex h-9 w-full rounded-md border border-input bg-background px-3 py-1.5 text-sm shadow-subtle focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 dark:bg-[#191919] dark:text-[#F1EEE9] dark:border-[#34312E] dark:focus-visible:border-[#D47A45] dark:focus-visible:ring-[#D47A45]/25',
        className,
      )}
      ref={ref}
      {...props}
    >
      {children}
    </select>
  ),
);
SelectField.displayName = 'SelectField';

export const Label = React.forwardRef<HTMLLabelElement, React.LabelHTMLAttributes<HTMLLabelElement>>(
  ({ className, ...props }, ref) => (
    <label ref={ref} className={cn('text-xs font-medium text-foreground/85', className)} {...props} />
  ),
);
Label.displayName = 'Label';
