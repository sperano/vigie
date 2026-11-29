<script lang="ts">
	import { ROUTE_LABELS, ROUTE_PATHS, type Route } from './lib/route';

	interface Props {
		route: Route;
		/** Whether the server relays the build queues: the Builds tab shows only then. */
		builds: boolean;
		onnavigate: (route: Route) => void;
	}

	let { route, builds, onnavigate }: Props = $props();

	const tabs = $derived<Route[]>(builds ? ['agents', 'builds'] : ['agents']);

	function follow(event: MouseEvent, to: Route): void {
		// A modified click opens a new tab or window, as any link's.
		if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
			return;
		}
		event.preventDefault();
		onnavigate(to);
	}
</script>

<nav aria-label="pages">
	<ul>
		{#each tabs as tab (tab)}
			<li>
				<a
					href={ROUTE_PATHS[tab]}
					aria-current={route === tab ? 'page' : undefined}
					onclick={(e) => follow(e, tab)}>{ROUTE_LABELS[tab]}</a
				>
			</li>
		{/each}
	</ul>
</nav>

<style>
	ul {
		display: flex;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
	}

	a {
		display: inline-block;
		padding: var(--space-1) var(--space-3);
		border-radius: var(--radius-sm);
		color: var(--color-header-muted);
		text-decoration: none;
		white-space: nowrap;
	}

	a:hover {
		background: var(--color-badge);
	}

	a[aria-current='page'] {
		background: var(--color-badge);
		color: var(--color-on-header);
		font-weight: 600;
	}

	a:focus-visible {
		outline-color: var(--color-focus-on-header);
	}
</style>
