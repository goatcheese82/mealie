import { tv, type VariantProps } from 'tailwind-variants';

/** The classes of a button. Use it to make a link look like a button. */
export const buttonVariants = tv({
	base: 'inline-flex items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50',
	variants: {
		variant: {
			default: 'bg-primary text-primary-foreground hover:bg-primary/90',
			outline: 'border border-input bg-card hover:bg-accent hover:text-accent-foreground',
			ghost: 'hover:bg-accent hover:text-accent-foreground',
			destructive: 'bg-destructive text-destructive-foreground hover:bg-destructive/90',
			link: 'text-link underline-offset-4 hover:underline'
		},
		size: { default: 'h-9 px-4 py-2', sm: 'h-8 px-3', icon: 'size-9' }
	},
	defaultVariants: { variant: 'default', size: 'default' }
});
export type ButtonVariant = VariantProps<typeof buttonVariants>['variant'];
export type ButtonSize = VariantProps<typeof buttonVariants>['size'];
