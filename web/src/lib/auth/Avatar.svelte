<script lang="ts">
	import { cn } from '#lib/utils.js';
	import { initials } from './initials.js';

	type Props = {
		user: { fullName?: string; username?: string } | null;
		class?: string;
	};
	let { user, class: className }: Props = $props();
</script>

<!-- The name of the person is next to each avatar, so the letters are not read out. -->
<span
	aria-hidden="true"
	class={cn(
		'flex size-7 shrink-0 items-center justify-center rounded-full bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground select-none',
		className
	)}
>
	{initials(user?.fullName, user?.username)}
</span>
