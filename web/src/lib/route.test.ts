import { expect, test } from 'vitest';
import { routeOf } from './route';

test.each([
	['/', 'agents'],
	['', 'agents'],
	['/builds', 'builds'],
	['/builds/', 'builds'],
	['/builds/x', 'agents'],
	['/buildsx', 'agents'],
	['/other', 'agents']
])('routeOf(%j) is %s', (path, want) => {
	expect(routeOf(path)).toBe(want);
});
