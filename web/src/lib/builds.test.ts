import { readFileSync } from 'node:fs';
import { describe, expect, test } from 'vitest';
import {
	build,
	buildJSON,
	buildsSnapshot,
	buildsSnapshotJSON,
	queue,
	TESTDATA
} from '../testing/buildsData';
import { decodeBuildsSnapshot } from './builds';
import { DecodeError } from './decode';

// The file internal/builds/types_test.go decodes, copied.
const TESTDATA_FILE = new URL('./testdata/snapshot.json', import.meta.url);

describe('decodeBuildsSnapshot', () => {
	test('decodes the Go tests snapshot', () => {
		const raw: unknown = JSON.parse(readFileSync(TESTDATA_FILE, 'utf8'));
		expect(decodeBuildsSnapshot(raw)).toEqual(TESTDATA);
	});

	test('the copy matches the Go tests file', () => {
		const goFile = new URL('../../../internal/builds/testdata/snapshot.json', import.meta.url);
		expect(readFileSync(TESTDATA_FILE, 'utf8')).toBe(readFileSync(goFile, 'utf8'));
	});

	test('round-trips what the test builders send', () => {
		expect(decodeBuildsSnapshot(buildsSnapshotJSON(TESTDATA))).toEqual(TESTDATA);
	});

	test('no builders field means the probes are off', () => {
		const got = decodeBuildsSnapshot({ generatedAt: '2026-11-28T12:05:00Z', queues: [] });
		expect(got.builders).toBeUndefined();
	});

	test('an empty builders array stays empty', () => {
		const got = decodeBuildsSnapshot({
			generatedAt: '2026-11-28T12:05:00Z',
			builders: [],
			queues: []
		});
		expect(got.builders).toEqual([]);
	});

	const withResult = (result: unknown) =>
		decodeBuildsSnapshot({
			...buildsSnapshotJSON(buildsSnapshot([queue({ image: 'a' })])),
			queues: [
				{
					image: 'a',
					environment: 'e',
					running: null,
					pending: [],
					finished: [{ ...buildJSON(build({ id: 'f', state: 'failed' })), result }]
				}
			]
		}).queues[0]?.finished[0]?.result;

	test('reads a failure result and its pin pull request', () => {
		expect(
			withResult({
				status: 'failed',
				step: 'push',
				error: 'denied',
				pinPullRequest: 'https://github.com/o/r/pull/1',
				log: 'tail'
			})
		).toEqual({
			status: 'failed',
			step: 'push',
			error: 'denied',
			pinPullRequest: 'https://github.com/o/r/pull/1'
		});
	});

	test.each([
		['a script URL', 'javascript:alert(1)'],
		['a relative URL', '/pull/1'],
		['a number', 7]
	])('drops a pin pull request that is %s', (_, pin) => {
		expect(withResult({ status: 'succeeded', pinPullRequest: pin })?.pinPullRequest).toBe('');
	});

	test('result fields of another type count as unset', () => {
		expect(withResult({ status: 1, step: null, error: {} })).toEqual({
			status: '',
			step: '',
			error: '',
			pinPullRequest: ''
		});
	});

	const valid = () => buildsSnapshotJSON(TESTDATA);
	const firstQueue = (s: Record<string, unknown>) => (s['queues'] as Record<string, unknown>[])[0]!;

	test.each([
		['not an object', () => [] as unknown, 'builds is not an object'],
		['queues missing', () => ({ ...valid(), queues: undefined }), 'builds.queues is not an array'],
		[
			'bad generatedAt',
			() => ({ ...valid(), generatedAt: 'soon' }),
			'builds.generatedAt is not a time'
		],
		[
			'builders not an array',
			() => ({ ...valid(), builders: {} }),
			'builds.builders is not an array'
		],
		[
			'builder without workers',
			() => ({
				...valid(),
				builders: [{ platform: 'linux/amd64', address: 'a', state: 'healthy' }]
			}),
			'builds.builders[0].workers is not a count'
		],
		[
			'running not a build',
			() => ({ ...valid(), queues: [{ ...firstQueue(valid()), running: 'x' }] }),
			'builds.queues[0].running is not an object'
		],
		[
			'running missing',
			() => ({ ...valid(), queues: [{ ...firstQueue(valid()), running: undefined }] }),
			'builds.queues[0].running is not an object'
		],
		[
			'pending missing',
			() => ({ ...valid(), queues: [{ ...firstQueue(valid()), pending: null }] }),
			'builds.queues[0].pending is not an array'
		],
		[
			'build without id',
			() => ({
				...valid(),
				queues: [{ ...firstQueue(valid()), pending: [{ ...buildJSON(build({ id: 'x' })), id: 3 }] }]
			}),
			'builds.queues[0].pending[0].id is not a string'
		],
		[
			'merged id not a string',
			() => ({
				...valid(),
				queues: [
					{
						...firstQueue(valid()),
						pending: [{ ...buildJSON(build({ id: 'x' })), mergedIds: [1] }]
					}
				]
			}),
			'builds.queues[0].pending[0].mergedIds[0] is not a string'
		],
		[
			'result not an object',
			() => ({
				...valid(),
				queues: [
					{ ...firstQueue(valid()), finished: [{ ...buildJSON(build({ id: 'x' })), result: 'ok' }] }
				]
			}),
			'builds.queues[0].finished[0].result is not an object'
		]
	])('refuses %s', (_, value, message) => {
		expect(() => decodeBuildsSnapshot(value())).toThrow(new DecodeError(message));
	});
});
