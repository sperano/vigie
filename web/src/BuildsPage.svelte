<script lang="ts">
	import { onMount, type Snippet } from 'svelte';
	import BuilderStrip from './BuilderStrip.svelte';
	import QueueCard from './QueueCard.svelte';
	import { APP_NAME } from './lib/format';
	import { decodeBuildsSnapshot, type BuildsSnapshot } from './lib/builds';
	import { BUILDS_EVENTS_PATH, type BuildsApi } from './lib/buildsApi';
	import { orderQueues, queueKey, serverNow, streamStatus } from './lib/buildsView';
	import { defaultTimer, LiveFeed, type Connection, type OpenStream, type Timer } from './lib/live';

	interface Props {
		api: BuildsApi;
		/** The tab bar, drawn in the header. */
		nav: Snippet;
		/** The browser's clock. */
		now: () => number;
		/** The page's ticking time, which moves the ages on. */
		time: number;
		openStream?: OpenStream;
		timer?: Timer;
	}

	let { api, nav, now, time, openStream, timer = defaultTimer }: Props = $props();

	let snapshot = $state<BuildsSnapshot>();
	/** The browser's time when snapshot arrived. */
	let receivedAt = $state(0);
	let connection = $state<Connection>({ state: 'connecting' });

	const queues = $derived(snapshot ? orderQueues(snapshot) : []);
	const fonderieNow = $derived(snapshot ? serverNow(snapshot.generatedAt, receivedAt, time) : 0);
	const status = $derived(streamStatus(connection));

	onMount(() => {
		const feed = new LiveFeed<BuildsSnapshot>({
			load: (signal) => api.snapshot(signal),
			url: BUILDS_EVENTS_PATH,
			decode: decodeBuildsSnapshot,
			onsnapshot: (next) => {
				receivedAt = now();
				snapshot = next;
			},
			onconnection: (c) => (connection = c),
			openStream,
			timer
		});
		feed.start();
		return () => feed.stop();
	});
</script>

<div class="page">
	<header>
		<h1>{APP_NAME}</h1>
		{@render nav()}
		<p class="stream {status.severity}" role="status">{status.text}</p>
	</header>
	<main>
		{#if snapshot}
			{#if snapshot.builders}<BuilderStrip builders={snapshot.builders} now={fonderieNow} />{/if}
			<div class="queues">
				{#each queues as queue (queueKey(queue))}
					<QueueCard {queue} now={fonderieNow} {api} {timer} />
				{:else}
					<p class="empty">fonderie lists no queues</p>
				{/each}
			</div>
		{/if}
	</main>
</div>

<style>
	.page {
		display: grid;
		grid-template-rows: auto minmax(0, 1fr);
		height: 100dvh;
	}

	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-4);
		padding: var(--space-3) var(--space-6);
		background: var(--color-header);
		color: var(--color-on-header);
	}

	h1 {
		margin: 0;
		font-size: var(--font-size-lg);
		font-weight: 700;
		letter-spacing: 0.02em;
	}

	.stream {
		margin: 0 0 0 auto;
		color: var(--color-header-muted);
	}

	.stream.failed,
	.stream.attention {
		color: var(--color-on-header);
		font-weight: 600;
	}

	main {
		overflow: auto;
		padding: var(--space-4) var(--space-6);
	}

	.queues {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 28rem), 1fr));
		gap: var(--space-4);
		align-items: start;
	}

	.empty {
		color: var(--color-muted);
	}

	@media (width < 40rem) {
		main {
			padding: var(--space-2);
		}
	}
</style>
