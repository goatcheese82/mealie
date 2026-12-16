<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	type Props = { tone?: 'error' | 'success' | 'info'; children: Snippet };
	let { tone = 'info', children }: Props = $props();
</script>

<div
	role={tone === 'error' ? 'alert' : 'status'}
	class={cn(
		'rounded-md border px-3 py-2 text-sm',
		tone === 'error' && 'border-destructive/40 bg-destructive/10 text-destructive',
		tone === 'success' && 'border-success-border bg-success-background text-success',
		tone === 'info' && 'bg-muted text-foreground'
	)}
>
	{@render children()}
</div>
