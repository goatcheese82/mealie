<script lang="ts" generics="T extends { id: string; name: string }">
	import Button from '#lib/components/ui/button.svelte';
	import Picker from '#lib/components/ui/picker.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Props = {
		/** The item that goes away. */
		name: string;
		/** Says what a merge does to this kind of item. */
		explanation: string;
		/** Finds the items that can take over. */
		search: (q: string) => Promise<T[]>;
		onmerge: (into: T) => void | Promise<void>;
		oncancel: () => void;
	};
	let { name, explanation, search, onmerge, oncancel }: Props = $props();

	let target = $state<T | null>(null);
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!target || busy) return;
		busy = true;
		try {
			await onmerge(target);
		} finally {
			busy = false;
		}
	}
</script>

<form class="grid max-w-xl gap-3" onsubmit={submit}>
	<Picker label={m.merge_into({ name })} bind:value={target} {search} />
	<p class="text-sm text-muted-foreground">{explanation}</p>
	<div class="flex flex-wrap gap-2">
		<Button type="submit" variant="destructive" disabled={!target || busy}>
			{target ? m.merge_submit_named({ into: target.name }) : m.merge_submit()}
		</Button>
		<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
	</div>
</form>
