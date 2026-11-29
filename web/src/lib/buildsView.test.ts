import { describe, expect, test } from 'vitest';
import { build, buildsSnapshot, GENERATED_AT, MINUTE_MS, queue } from '../testing/buildsData';
import {
	attemptText,
	builderSeverity,
	dueText,
	durationText,
	failureText,
	finishedLabel,
	finishedSeverity,
	finishedText,
	formatSpan,
	idleText,
	mergedText,
	orderQueues,
	platformLabel,
	refText,
	requestText,
	serverNow,
	shortSha,
	startedText,
	streamStatus
} from './buildsView';

const SECOND_MS = 1000;
const HOUR_MS = 60 * MINUTE_MS;
const NOW = GENERATED_AT;
const RESULT = { status: '', step: '', error: '', pinPullRequest: '' };

describe('formatSpan', () => {
	test.each([
		[-5 * SECOND_MS, '0 s'],
		[0, '0 s'],
		[59 * SECOND_MS, '59 s'],
		[MINUTE_MS, '1 min'],
		[12 * MINUTE_MS + 59 * SECOND_MS, '12 min'],
		[HOUR_MS, '1 h'],
		[47 * HOUR_MS, '1 d']
	])('%d ms is %s', (ms, want) => {
		expect(formatSpan(ms)).toBe(want);
	});
});

test('serverNow moves generatedAt on by the time since the page received it', () => {
	expect(serverNow(GENERATED_AT, 1000, 4000)).toBe(GENERATED_AT + 3000);
	expect(serverNow(GENERATED_AT, 4000, 1000)).toBe(GENERATED_AT);
});

test('orderQueues puts running or pending queues first, then by image and environment', () => {
	const idleA = queue({ image: 'a' });
	const idleB = queue({ image: 'b', environment: 'x' });
	const idleB2 = queue({ image: 'b', environment: 'w' });
	const pendingZ = queue({ image: 'z', pending: [build({ id: 'p' })] });
	const runningM = queue({ image: 'm', running: build({ id: 'r', state: 'running' }) });
	const got = orderQueues(buildsSnapshot([idleB, pendingZ, idleA, runningM, idleB2]));
	expect(got.map((q) => `${q.image}/${q.environment}`)).toEqual([
		'm/hollingsworth',
		'z/hollingsworth',
		'a/hollingsworth',
		'b/w',
		'b/x'
	]);
});

test.each([
	['0123456789abcdef', '0123456'],
	['abc', 'abc'],
	['', '']
])('shortSha(%s) is %s', (sha, want) => {
	expect(shortSha(sha)).toBe(want);
});

test.each([
	['main', '', 'main'],
	['main', 'main', 'main'],
	['refs/pull/3/head', 'feat', 'refs/pull/3/head (feat)']
])('refText(%s, %s) is %s', (ref, branch, want) => {
	expect(refText({ ref, branch })).toBe(want);
});

test.each([
	['api', 'eric', 'api · eric'],
	['push', '', 'push']
])('requestText(%s, %s) is %s', (source, requestedBy, want) => {
	expect(requestText({ source, requestedBy })).toBe(want);
});

test.each([
	['linux/amd64', 'amd64'],
	['linux/arm64', 'arm64'],
	['darwin/arm64', 'darwin/arm64']
])('platformLabel(%s) is %s', (platform, want) => {
	expect(platformLabel(platform)).toBe(want);
});

test.each([
	['healthy', 'quiet'],
	['refused', 'attention'],
	['unreachable', 'failed'],
	['mystery', 'attention']
])('a %s builder state is %s', (state, want) => {
	expect(builderSeverity({ state })).toBe(want);
});

describe('finished states', () => {
	test.each([
		['succeeded', '', 'succeeded', 'quiet'],
		['succeeded', 'already-pinned', 'already-pinned', 'quiet'],
		['failed', 'already-pinned', 'failed', 'failed'],
		['superseded', '', 'superseded', 'attention'],
		['deferred', '', 'deferred', 'attention'],
		['cancelled', '', 'cancelled', 'attention'],
		['failed', 'retry-exhausted', 'failed', 'failed'],
		['lost', '', 'lost', 'attention']
	])('%s with result status %j shows %s as %s', (state, status, label, severity) => {
		const b = { state, result: status === '' ? undefined : { ...RESULT, status } };
		expect(finishedLabel(b)).toBe(label);
		expect(finishedSeverity(b)).toBe(severity);
	});
});

describe('times', () => {
	test('startedText', () => {
		expect(startedText({ startedAt: NOW - 12 * MINUTE_MS }, NOW)).toBe('started 12 min ago');
		expect(startedText({ startedAt: undefined }, NOW)).toBe('');
	});

	test('dueText only while notBefore is ahead', () => {
		expect(dueText({ notBefore: NOW + 3 * MINUTE_MS }, NOW)).toBe('due in 3 min');
		expect(dueText({ notBefore: NOW }, NOW)).toBe('');
		expect(dueText({ notBefore: NOW - MINUTE_MS }, NOW)).toBe('');
		expect(dueText({ notBefore: undefined }, NOW)).toBe('');
	});

	test('finishedText', () => {
		expect(finishedText({ finishedAt: NOW - 3 * HOUR_MS }, NOW)).toBe('finished 3 h ago');
		expect(finishedText({ finishedAt: undefined }, NOW)).toBe('');
	});

	test('durationText needs both ends', () => {
		expect(durationText({ startedAt: NOW - 9 * MINUTE_MS, finishedAt: NOW })).toBe('took 9 min');
		expect(durationText({ startedAt: undefined, finishedAt: NOW })).toBe('');
		expect(durationText({ startedAt: NOW, finishedAt: undefined })).toBe('');
	});
});

test.each([
	[[], ''],
	[['a'], '+1 merged'],
	[['a', 'b'], '+2 merged']
])('mergedText(%j) is %s', (mergedIds, want) => {
	expect(mergedText({ mergedIds })).toBe(want);
});

test.each([
	[1, ''],
	[2, 'attempt 2']
])('attemptText(%d) is %s', (attempt, want) => {
	expect(attemptText({ attempt })).toBe(want);
});

describe('failureText', () => {
	test.each([
		[
			'step and error',
			{ state: 'failed', reason: 'r', result: { ...RESULT, step: 'push', error: 'denied' } },
			'push: denied'
		],
		[
			'error alone',
			{ state: 'failed', reason: 'r', result: { ...RESULT, error: 'denied' } },
			'denied'
		],
		[
			'no result error: the reason',
			{ state: 'failed', reason: 'no result', result: undefined },
			'no result'
		],
		[
			'not a failure',
			{ state: 'superseded', reason: 'newer', result: { ...RESULT, error: 'x' } },
			''
		]
	])('%s', (_, b, want) => {
		expect(failureText(b)).toBe(want);
	});
});

describe('idleText', () => {
	test('names the last completion', () => {
		const q = queue({
			image: 'a',
			finished: [build({ id: 'f', state: 'succeeded', finishedAt: NOW - 2 * HOUR_MS })]
		});
		expect(idleText(q, NOW)).toBe('idle · last succeeded · finished 2 h ago');
	});

	test('a queue that never built is just idle', () => {
		expect(idleText(queue({ image: 'a' }), NOW)).toBe('idle');
	});
});

describe('streamStatus', () => {
	test.each([
		[{ state: 'connecting' } as const, 'connecting…', 'quiet'],
		[{ state: 'live' } as const, 'connected', 'busy'],
		[{ state: 'reconnecting' } as const, 'connection lost, reconnecting…', 'attention'],
		[
			{ state: 'retrying', error: 'dial tcp: refused', retryInMs: 2000, status: 502 } as const,
			'fonderie down: dial tcp: refused · retrying in 2s',
			'failed'
		],
		[
			{ state: 'retrying', error: 'no builds snapshot yet', retryInMs: 1500, status: 503 } as const,
			'error: no builds snapshot yet · retrying in 2s',
			'failed'
		],
		[
			{ state: 'retrying', error: 'offline', retryInMs: 1000 } as const,
			'error: offline · retrying in 1s',
			'failed'
		]
	])('%j', (c, text, severity) => {
		expect(streamStatus(c)).toEqual({ text, severity });
	});
});
