import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { userEvent } from 'vitest/browser';
import { flushSync } from 'svelte';
import App, { TICK_MS } from './App.svelte';
import { NOTICE_MS } from './QueueCard.svelte';
import { ApiError } from './lib/api';
import type { BuildsSnapshot } from './lib/builds';
import { CancelRefusedError } from './lib/buildsApi';
import { render } from './render';
import { BOARD } from './testing/board';
import { TEST_NOW } from './testing/builders';
import {
	build,
	buildsSnapshot,
	buildsSnapshotJSON,
	GENERATED_AT,
	MINUTE_MS,
	queue,
	TESTDATA
} from './testing/buildsData';
import { FakeBuildsApi, FakeRouter } from './testing/buildsFakes';
import {
	deferred,
	FakeApi,
	FakeStreams,
	FakeTimers,
	settle,
	type FakeStream
} from './testing/fakes';

const BUILDS_ON = { ...BOARD, features: { builds: true } };
const BUILDS_EVENTS = '/api/v1/builds/events';
/** More presses of Tab than the board has focusable elements. */
const MAX_TABS = 50;

const RUNNING = build({
	id: 'run-1',
	state: 'running',
	sha: '0123456789abcdef0123456789abcdef01234567',
	startedAt: GENERATED_AT - 12 * MINUTE_MS,
	attempt: 2,
	taskName: 'image-build-vigie-run-1'
});
const QUEUED = build({ id: 'pend-1', state: 'queued' });
const WAITING = build({
	id: 'pend-2',
	state: 'waiting',
	source: 'push',
	requestedBy: 'github:eric',
	reason: 'missing required checks: ci',
	notBefore: GENERATED_AT + 3 * MINUTE_MS,
	mergedIds: ['a', 'b']
});
const BUSY = buildsSnapshot([
	queue({ image: 'vigie', running: RUNNING, pending: [QUEUED, WAITING] })
]);

let api: FakeApi;
let buildsApi: FakeBuildsApi;
let streams: FakeStreams;
let timers: FakeTimers;
let router: FakeRouter;
let page: HTMLElement;

beforeEach(() => {
	api = new FakeApi();
	buildsApi = new FakeBuildsApi();
	streams = new FakeStreams();
	timers = new FakeTimers();
	router = new FakeRouter('/builds');
});

afterEach(() => {
	vi.useRealTimers();
});

/** Mounts the app at router's path and lets the board's snapshot and stream arrive. */
async function mountApp(board = BUILDS_ON): Promise<void> {
	page = render(App, {
		api,
		buildsApi,
		router,
		openStream: streams.open,
		timer: timers.timer,
		now: () => TEST_NOW
	});
	api.answer(board);
	await settle();
	flushSync();
}

/** Mounts the Builds page with first as fonderie's snapshot, its stream open. */
async function mountBuilds(first: BuildsSnapshot = BUSY): Promise<void> {
	await mountApp();
	buildsApi.answer(first);
	await settle();
	buildsStream().open();
	flushSync();
}

function buildsStream(): FakeStream {
	const s = streams.opened.filter((o) => o.url === BUILDS_EVENTS).at(-1);
	if (!s) throw new Error('no builds stream opened');
	return s;
}

function sendBuilds(s: BuildsSnapshot): void {
	buildsStream().sendData(JSON.stringify(buildsSnapshotJSON(s)));
	flushSync();
}

const tabs = () => [...page.querySelectorAll('nav a')].map((a) => a.textContent?.trim());
const cancelButtons = () => [...page.querySelectorAll<HTMLButtonElement>('button.cancel')];
const buildRow = (id: string) => page.querySelector<HTMLElement>(`li[data-id="${id}"]`)!;
const text = (el: Element | null | undefined) => el?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const streamText = () => text(page.querySelector('.stream'));
const button = (within: Element, label: string) =>
	[...within.querySelectorAll('button')].find((b) => b.textContent?.trim() === label)!;

describe('tab bar', () => {
	test('hides the Builds tab while the server reports builds off', async () => {
		router = new FakeRouter('/');
		await mountApp(BOARD);
		expect(tabs()).toEqual(['Agents']);
	});

	test('shows the Builds tab when on and goes there on click', async () => {
		router = new FakeRouter('/');
		await mountApp();
		expect(tabs()).toEqual(['Agents', 'Builds']);
		expect(page.querySelector('nav a[aria-current="page"]')?.textContent).toBe('Agents');
		await userEvent.click(page.querySelector('nav a[href="/builds"]')!);
		flushSync();
		expect(router.pushed).toEqual(['/builds']);
		expect(buildsApi.calls).toEqual(['snapshot']);
		expect(page.querySelector('nav a[aria-current="page"]')?.textContent).toBe('Builds');
	});

	test('the tabs are reachable by keyboard, and Enter follows one', async () => {
		router = new FakeRouter('/');
		await mountApp();
		// Tab goes round the page; the two tabs come one after the other.
		const reached: string[] = [];
		for (let i = 0; i < MAX_TABS && document.activeElement?.textContent !== 'Builds'; i++) {
			await userEvent.tab();
			if (document.activeElement?.closest('nav'))
				reached.push(document.activeElement.textContent ?? '');
		}
		expect(reached).toEqual(['Agents', 'Builds']);
		await userEvent.keyboard('{Enter}');
		await settle();
		flushSync();
		expect(router.pushed).toEqual(['/builds']);
		expect(api.calls).not.toContain('refresh false false');
	});

	test('follows the history back to the board', async () => {
		await mountBuilds();
		router.go('/');
		flushSync();
		expect(page.querySelector('nav a[aria-current="page"]')?.textContent).toBe('Agents');
		expect(page.querySelector('table')).not.toBeNull();
		expect(buildsStream().closed).toBe(true);
	});

	test('/builds with builds off says so', async () => {
		await mountApp(BOARD);
		expect(text(page.querySelector('[role="status"]'))).toBe(
			'image builds are not configured on this server'
		);
		expect(buildsApi.calls).toEqual([]);
	});

	test('/builds says connecting until the board snapshot arrives', async () => {
		page = render(App, {
			api,
			buildsApi,
			router,
			openStream: streams.open,
			timer: timers.timer,
			now: () => TEST_NOW
		});
		flushSync();
		expect(text(page.querySelector('[role="status"]'))).toBe('connecting…');
	});

	test('/builds shows the board load failure and its retry', async () => {
		page = render(App, {
			api,
			buildsApi,
			router,
			openStream: streams.open,
			timer: timers.timer,
			now: () => TEST_NOW
		});
		api.fail(new ApiError(500, 'snapshot broke'));
		await settle();
		flushSync();
		const line = page.querySelector('[role="status"]');
		expect(text(line)).toBe('error: snapshot broke · retrying in 1s');
		expect(line?.classList.contains('error')).toBe(true);
	});

	test.each<[string, MouseEventInit]>([
		['ctrl', { ctrlKey: true }],
		['meta', { metaKey: true }],
		['shift', { shiftKey: true }],
		['alt', { altKey: true }],
		['middle-button', { button: 1 }]
	])('a %s click on a tab leaves it to the browser', async (_name, modifier) => {
		router = new FakeRouter('/');
		await mountApp();
		const tab = page.querySelector<HTMLAnchorElement>('nav a[href="/builds"]')!;
		// Svelte delegates onclick to its root, so a window listener runs after TabBar's
		// handler: it records whether TabBar cancelled the click, then stops the browser
		// opening a new tab so the test page stays where it is.
		let cancelledByTabBar: boolean | undefined;
		const settleClick = (e: Event) => {
			cancelledByTabBar = e.defaultPrevented;
			e.preventDefault();
		};
		window.addEventListener('click', settleClick);
		try {
			tab.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ...modifier }));
		} finally {
			window.removeEventListener('click', settleClick);
		}
		flushSync();
		expect(cancelledByTabBar).toBe(false);
		expect(router.pushed).toEqual([]);
		expect(page.querySelector('nav a[aria-current="page"]')?.textContent).toBe('Agents');
		expect(page.querySelector('table')).not.toBeNull();
	});

	test('the board keys do nothing on the Builds page', async () => {
		await mountBuilds();
		await userEvent.keyboard('r');
		await settle();
		expect(api.calls).toEqual(['snapshot false false']);
	});
});

describe('queues', () => {
	test('a running and two pending builds give three Cancel buttons', async () => {
		await mountBuilds();
		expect(cancelButtons()).toHaveLength(3);
		expect(text(buildRow('run-1').querySelector('.what'))).toBe(
			'main 0123456 api · eric · started 12 min ago · attempt 2'
		);
		expect(buildRow('run-1').querySelector('.sha')?.getAttribute('title')).toBe(RUNNING.sha);
		expect(text(buildRow('run-1').querySelector('.task'))).toBe('image-build-vigie-run-1');
		expect(text(buildRow('pend-2').querySelector('.what'))).toBe(
			'waiting main push · github:eric · due in 3 min · +2 merged'
		);
		expect(text(buildRow('pend-2').querySelector('.reason'))).toBe('missing required checks: ci');
		expect(text(buildRow('pend-1').querySelector('.what'))).toBe('queued main api · eric');
	});

	test('the ages move on with the page clock', async () => {
		vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
		let now = TEST_NOW;
		page = render(App, {
			api,
			buildsApi,
			router,
			openStream: streams.open,
			timer: timers.timer,
			now: () => now
		});
		api.answer(BUILDS_ON);
		await settle();
		buildsApi.answer(BUSY);
		await settle();
		flushSync();
		expect(text(buildRow('run-1').querySelector('.what'))).toContain('started 12 min ago');
		now += 2 * MINUTE_MS;
		vi.advanceTimersByTime(TICK_MS);
		flushSync();
		expect(text(buildRow('run-1').querySelector('.what'))).toContain('started 14 min ago');
	});

	test('an empty snapshot shows every queue idle', async () => {
		await mountBuilds(buildsSnapshot([queue({ image: 'a' }), queue({ image: 'b' })]));
		const cards = [...page.querySelectorAll('section.queue')];
		expect(cards.map((c) => text(c.querySelector('h2')))).toEqual([
			'a hollingsworth',
			'b hollingsworth'
		]);
		expect(cards.map((c) => text(c.querySelector('.idle-line')))).toEqual(['idle', 'idle']);
		expect(cancelButtons()).toHaveLength(0);
	});

	test('orders busy queues first and shows an idle one with its last completion', async () => {
		await mountBuilds(TESTDATA);
		const cards = [...page.querySelectorAll('section.queue')];
		expect(cards.map((c) => text(c.querySelector('h2')))).toEqual([
			'puckdb hollingsworth',
			'vigie hollingsworth'
		]);
		const recent = cards[0]!.querySelector('details')!;
		expect(recent.open).toBe(false);
		expect(text(recent.querySelector('summary'))).toBe('Recent · last 2');
		expect([...recent.querySelectorAll('li')].map(text)).toEqual([
			'cancelled v1.2 finished 1 d ago',
			'succeeded main fedcba9 finished 2 d ago · took 8 min'
		]);
		expect(recent.querySelector('.severity-pill')?.className).toContain('attention');
	});

	test('a failure shows its step and error, and the pin pull request links', async () => {
		const failed = build({
			id: 'f1',
			state: 'failed',
			finishedAt: GENERATED_AT - MINUTE_MS,
			result: {
				status: 'failed',
				step: 'push',
				error: 'denied',
				pinPullRequest: 'https://github.com/o/r/pull/1'
			}
		});
		await mountBuilds(buildsSnapshot([queue({ image: 'a', finished: [failed] })]));
		expect(text(page.querySelector('.idle-line'))).toBe('idle · last failed · finished 1 min ago');
		const item = buildRow('f1');
		expect(item.querySelector('.severity-pill')?.className).toContain('failed');
		expect(text(item.querySelector('.failure'))).toBe('push: denied');
		expect(item.querySelector('a')?.getAttribute('href')).toBe('https://github.com/o/r/pull/1');
	});
});

describe('builders', () => {
	test('an unreachable builder is a failed chip described by its error', async () => {
		await mountBuilds(TESTDATA);
		const chips = [...page.querySelectorAll<HTMLElement>('ul.builders li')];
		expect(chips.map(text)).toEqual([
			'amd64 healthy since 4 h 1 worker',
			'arm64 unreachable since 15 min context deadline exceeded'
		]);
		const arm = chips[1]!;
		expect(arm.querySelector('.severity-pill')?.classList.contains('failed')).toBe(true);
		expect(arm.classList.contains('failed')).toBe(true);
		expect(arm.title).toBe('context deadline exceeded');
		const described = document.getElementById(arm.getAttribute('aria-describedby') ?? '');
		expect(described?.textContent).toBe('context deadline exceeded');
		expect(chips[0]!.hasAttribute('aria-describedby')).toBe(false);
		expect(chips[0]!.querySelector('.severity-pill')?.classList.contains('quiet')).toBe(true);
	});

	test('a snapshot without builders draws no strip', async () => {
		await mountBuilds({ ...TESTDATA, builders: undefined });
		expect(page.querySelector('ul.builders')).toBeNull();
		expect(page.querySelectorAll('section.queue')).toHaveLength(2);
	});
});

describe('cancel', () => {
	test('asks first, focuses Confirm, then sends the DELETE and marks the row', async () => {
		await mountBuilds();
		const answer = deferred<void>();
		buildsApi.cancelAnswer = () => answer.promise;
		await userEvent.click(button(buildRow('pend-1'), 'Cancel'));
		flushSync();
		expect(text(buildRow('pend-1').querySelector('.question'))).toBe('Cancel build pend-1?');
		expect(document.activeElement).toBe(button(buildRow('pend-1'), 'Confirm'));
		expect(buildsApi.calls).toEqual(['snapshot']);
		await userEvent.keyboard('{Enter}');
		await settle();
		flushSync();
		expect(buildsApi.calls).toEqual(['snapshot', 'cancel pend-1']);
		expect(text(buildRow('pend-1').querySelector('.act'))).toBe('cancelling…');
		answer.resolve();
		await settle();
		flushSync();
		expect(text(buildRow('pend-1').querySelector('.act'))).toBe('cancelling…');
		sendBuilds(buildsSnapshot([queue({ image: 'vigie', running: RUNNING, pending: [WAITING] })]));
		expect(page.querySelector('li[data-id="pend-1"]')).toBeNull();
		expect(cancelButtons()).toHaveLength(2);
	});

	test('Keep sends nothing', async () => {
		await mountBuilds();
		await userEvent.click(button(buildRow('run-1'), 'Cancel'));
		flushSync();
		await userEvent.click(button(buildRow('run-1'), 'Keep'));
		flushSync();
		expect(buildsApi.calls).toEqual(['snapshot']);
		expect(cancelButtons()).toHaveLength(3);
	});

	test('a 409 shows fonderie message in the card for 5 s', async () => {
		await mountBuilds();
		buildsApi.cancelAnswer = () =>
			Promise.reject(new CancelRefusedError('not cancellable', 'succeeded'));
		await userEvent.click(button(buildRow('run-1'), 'Cancel'));
		flushSync();
		await userEvent.click(button(buildRow('run-1'), 'Confirm'));
		await settle();
		flushSync();
		const card = page.querySelector('section.queue')!;
		expect(text(card.querySelector('[role="alert"]'))).toBe(
			'build run-1: not cancellable (succeeded)'
		);
		expect(button(buildRow('run-1'), 'Cancel')).toBeDefined();
		expect(timers.pending.map((t) => t.ms)).toEqual([NOTICE_MS]);
		timers.fire();
		flushSync();
		expect(card.querySelector('[role="alert"]')).toBeNull();
	});

	test('another failure names the cancel', async () => {
		await mountBuilds();
		buildsApi.cancelAnswer = () => Promise.reject(new ApiError(502, 'fonderie: dial tcp: refused'));
		await userEvent.click(button(buildRow('pend-1'), 'Cancel'));
		flushSync();
		await userEvent.click(button(buildRow('pend-1'), 'Confirm'));
		await settle();
		flushSync();
		const card = page.querySelector('section.queue')!;
		expect(text(card.querySelector('[role="alert"]'))).toBe(
			'cancel pend-1: fonderie: dial tcp: refused'
		);
		expect(button(buildRow('pend-1'), 'Cancel')).toBeDefined();
		expect(text(buildRow('pend-1').querySelector('.act'))).toBe('Cancel');
		expect(timers.pending.map((t) => t.ms)).toEqual([NOTICE_MS]);
		timers.fire();
		flushSync();
		expect(card.querySelector('[role="alert"]')).toBeNull();
	});

	test('a cancel answered after its card is gone arms no notice timer', async () => {
		await mountBuilds();
		const answer = deferred<void>();
		buildsApi.cancelAnswer = () => answer.promise;
		await userEvent.click(button(buildRow('pend-1'), 'Cancel'));
		flushSync();
		await userEvent.click(button(buildRow('pend-1'), 'Confirm'));
		await settle();
		sendBuilds(buildsSnapshot([queue({ image: 'other' })]));
		answer.reject(new ApiError(502, 'fonderie: dial tcp: refused'));
		await settle();
		flushSync();
		expect(timers.pending).toEqual([]);
	});

	test('an empty queue list says so', async () => {
		await mountBuilds(buildsSnapshot([]));
		expect(text(page.querySelector('p.empty'))).toBe('fonderie lists no queues');
		expect(page.querySelector('section.queue')).toBeNull();
	});
});

describe('stream status', () => {
	test('connected once the stream opens, reconnecting when it drops', async () => {
		await mountBuilds();
		expect(streamText()).toBe('connected');
		buildsStream().drop();
		flushSync();
		expect(streamText()).toBe('connection lost, reconnecting…');
	});

	test('says fonderie is down when the server answers 502, then retries', async () => {
		await mountApp();
		buildsApi.fail(new ApiError(502, 'fonderie: dial tcp: refused'));
		await settle();
		flushSync();
		expect(streamText()).toBe('fonderie down: fonderie: dial tcp: refused · retrying in 1s');
		expect(page.querySelector('.stream')?.classList.contains('failed')).toBe(true);
		timers.fire();
		await settle();
		expect(buildsApi.calls).toEqual(['snapshot', 'snapshot']);
	});
});
