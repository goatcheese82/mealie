<script lang="ts">
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Props = { name: string; onedit: () => void; ondelete: () => void | Promise<void> };
	let { name, onedit, ondelete }: Props = $props();
	let confirming = $state(false);
</script>

{#if confirming}
	<span class="text-sm">{m.data_delete_confirm({ name })}</span>
	<Button
		variant="destructive"
		size="sm"
		onclick={async () => {
			await ondelete();
			confirming = false;
		}}
	>
		{m.data_delete()}
	</Button>
	<Button variant="outline" size="sm" onclick={() => (confirming = false)}>{m.cancel()}</Button>
{:else}
	<Button variant="outline" size="sm" aria-label={m.data_edit_named({ name })} onclick={onedit}>
		{m.data_edit()}
	</Button>
	<Button
		variant="outline"
		size="sm"
		aria-label={m.data_delete_named({ name })}
		onclick={() => (confirming = true)}
	>
		{m.data_delete()}
	</Button>
{/if}
