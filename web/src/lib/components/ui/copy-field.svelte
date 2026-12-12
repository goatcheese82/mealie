<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import Button from './button.svelte';

	type Props = { label: string; value: string };
	let { label, value }: Props = $props();
	let copied = $state(false);

	async function copy() {
		await navigator.clipboard.writeText(value);
		copied = true;
		setTimeout(() => (copied = false), 2000);
	}
</script>

<div class="grid gap-1.5">
	<span class="text-sm font-medium">{label}</span>
	<div class="flex gap-2">
		<input
			readonly
			{value}
			aria-label={label}
			class="h-9 min-w-0 flex-1 rounded-md border bg-muted px-3 font-mono text-xs"
			onfocus={(e) => e.currentTarget.select()}
		/>
		<Button variant="outline" onclick={copy}>{copied ? m.copied() : m.copy()}</Button>
	</div>
</div>
