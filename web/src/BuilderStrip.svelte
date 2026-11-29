<script lang="ts">
	import type { Builder } from './lib/builds';
	import { builderSeverity, formatSpan, platformLabel } from './lib/buildsView';

	interface Props {
		builders: readonly Builder[];
		/** fonderie's time now, which "since" is computed against. */
		now: number;
	}

	let { builders, now }: Props = $props();
	const uid = $props.id();

	const workersText = (n: number) => (n === 1 ? '1 worker' : `${n} workers`);
</script>

<ul class="builders" aria-label="builders">
	{#each builders as builder, i (builder.platform)}
		<li
			class="builder {builderSeverity(builder)}"
			title={builder.error || undefined}
			aria-describedby={builder.error ? `${uid}-error-${i}` : undefined}
		>
			<span class="platform">{platformLabel(builder.platform)}</span>
			<span class="severity-pill {builderSeverity(builder)}">{builder.state}</span>
			<span class="since">since {formatSpan(now - builder.since)}</span>
			{#if builder.state === 'healthy'}<span class="workers">{workersText(builder.workers)}</span
				>{/if}
			{#if builder.error}<span id="{uid}-error-{i}" class="visually-hidden">{builder.error}</span
				>{/if}
		</li>
	{/each}
</ul>

<style>
	.builders {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		margin: 0 0 var(--space-4);
		padding: 0;
		list-style: none;
	}

	.builder {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		padding: var(--space-1) var(--space-3);
		border: 1px solid var(--color-border);
		border-radius: var(--radius-pill);
		background: var(--color-surface);
	}

	.platform {
		font-weight: 600;
	}

	.since,
	.workers {
		color: var(--color-muted);
		font-size: var(--font-size-xs);
	}
</style>
