<script lang="ts">
	type Props = {
		/** The question that the choices answer. */
		legend: string;
		value: string;
		options: { value: string; label: string }[];
		/** Runs after a click, a tap or Enter on a choice. The arrow keys do not run it. */
		onpicked?: () => void;
	};
	let { legend, value = $bindable(), options, onpicked }: Props = $props();

	const name = $props.id();
</script>

<fieldset class="grid">
	<legend
		class="px-2 pt-1 pb-1.5 text-xs font-medium tracking-wide text-muted-foreground uppercase"
	>
		{legend}
	</legend>
	{#each options as option (option.value)}
		<label
			class="flex min-h-10 cursor-pointer items-center gap-2.5 rounded-md px-2 text-sm hover:bg-accent hover:text-accent-foreground has-checked:font-medium"
		>
			<!-- A browser also sends a click when an arrow key picks. That click has detail 0. -->
			<input
				type="radio"
				{name}
				value={option.value}
				bind:group={value}
				class="size-4 accent-primary"
				onclick={(e) => {
					if (e.detail === 0) return;
					// The panel can close before the browser reports the change.
					value = option.value;
					onpicked?.();
				}}
				onkeydown={(e) => {
					if (e.key !== 'Enter') return;
					// Without this, the key also presses the control that gets the focus next.
					e.preventDefault();
					onpicked?.();
				}}
			/>
			{option.label}
		</label>
	{/each}
</fieldset>
