import { describe, expect, test } from 'vitest';
import { buildsSnapshotJSON, TESTDATA } from '../testing/buildsData';
import { ApiError } from './api';
import { buildPath, CancelRefusedError, createBuildsApi } from './buildsApi';
import { DecodeError } from './decode';

interface Call {
	url: string;
	method: string;
}

function fakeFetch(respond: () => Response): { fetcher: typeof fetch; calls: Call[] } {
	const calls: Call[] = [];
	const fetcher = (async (input: RequestInfo | URL, init?: RequestInit) => {
		calls.push({ url: String(input), method: init?.method ?? 'GET' });
		return respond();
	}) as typeof fetch;
	return { fetcher, calls };
}

const json = (body: unknown, status = 200) =>
	new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

test('buildPath escapes the id', () => {
	expect(buildPath('a/b c')).toBe('/api/v1/builds/a%2Fb%20c');
});

describe('snapshot', () => {
	test('decodes the relayed snapshot', async () => {
		const { fetcher, calls } = fakeFetch(() => json(buildsSnapshotJSON(TESTDATA)));
		await expect(createBuildsApi(fetcher).snapshot()).resolves.toEqual(TESTDATA);
		expect(calls).toEqual([{ url: '/api/v1/builds', method: 'GET' }]);
	});

	test('a 502 carries the status and the server message', async () => {
		const { fetcher } = fakeFetch(() => json({ error: 'fonderie: dial tcp: refused' }, 502));
		const err = await createBuildsApi(fetcher)
			.snapshot()
			.catch((e: unknown) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err).toMatchObject({ status: 502, message: 'fonderie: dial tcp: refused' });
	});

	test('an unreadable snapshot is a DecodeError', async () => {
		const { fetcher } = fakeFetch(() => json({ queues: [] }));
		await expect(createBuildsApi(fetcher).snapshot()).rejects.toBeInstanceOf(DecodeError);
	});
});

describe('cancel', () => {
	test('sends a DELETE', async () => {
		const { fetcher, calls } = fakeFetch(() => json({ id: 'b1', state: 'cancelled' }));
		await createBuildsApi(fetcher).cancel('b1');
		expect(calls).toEqual([{ url: '/api/v1/builds/b1', method: 'DELETE' }]);
	});

	test('a 409 carries fonderie message and state', async () => {
		const { fetcher } = fakeFetch(() =>
			json({ error: 'not cancellable', state: 'succeeded' }, 409)
		);
		const err = await createBuildsApi(fetcher)
			.cancel('b1')
			.catch((e: unknown) => e);
		expect(err).toBeInstanceOf(CancelRefusedError);
		expect((err as CancelRefusedError).message).toBe('not cancellable (succeeded)');
		expect((err as CancelRefusedError).state).toBe('succeeded');
		expect((err as CancelRefusedError).status).toBe(409);
	});

	test('a 409 without a state is the message alone', async () => {
		const { fetcher } = fakeFetch(() => json({ error: 'not cancellable' }, 409));
		await expect(createBuildsApi(fetcher).cancel('b1')).rejects.toThrow(/^not cancellable$/);
	});

	test('a 409 that is not JSON says the status', async () => {
		const { fetcher } = fakeFetch(
			() => new Response('<html>', { status: 409, statusText: 'Conflict' })
		);
		await expect(createBuildsApi(fetcher).cancel('b1')).rejects.toMatchObject({
			name: 'CancelRefusedError',
			message: '409 Conflict',
			state: ''
		});
	});

	test('another failure is an ApiError with the server message', async () => {
		const { fetcher } = fakeFetch(() => json({ error: 'no build b1' }, 404));
		const err = await createBuildsApi(fetcher)
			.cancel('b1')
			.catch((e: unknown) => e);
		expect(err).not.toBeInstanceOf(CancelRefusedError);
		expect(err).toBeInstanceOf(ApiError);
		expect(err).toMatchObject({ status: 404, message: 'no build b1' });
	});
});
