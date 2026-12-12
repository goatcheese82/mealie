<script lang="ts">
	type Props = { label: string; checked?: boolean; disabled?: boolean };
	let { label, checked = $bindable(false), disabled = false }: Props = $props();
</script>

<label class="flex items-center gap-2 text-sm">
	<input type="checkbox" class="size-4 accent-primary" bind:checked {disabled} />
	{label}
</label>
