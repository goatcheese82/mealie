<script lang="ts">
	import type { HTMLButtonAttributes } from 'svelte/elements';
	import { cn } from '#lib/utils.js';
	import { buttonVariants, type ButtonSize, type ButtonVariant } from './button-variants.js';

	type Props = HTMLButtonAttributes & { variant?: ButtonVariant; size?: ButtonSize };
	let { class: className, variant, size, type = 'button', children, ...rest }: Props = $props();
</script>

<button {type} class={cn(buttonVariants({ variant, size }), className)} {...rest}>
	{@render children?.()}
</button>
