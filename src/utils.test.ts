import { extractErrorMessage, parseListResponse, parseScopedTags, resolveTimeZone } from './utils';

describe('parseListResponse', () => {
  it('returns string entries of a results array', () => {
    expect(parseListResponse({ results: ['cpu', 'mem', 42, null, 'disk'] })).toEqual(['cpu', 'mem', 'disk']);
  });

  it('returns an empty array for unexpected shapes', () => {
    expect(parseListResponse(undefined)).toEqual([]);
    expect(parseListResponse(null)).toEqual([]);
    expect(parseListResponse('cpu')).toEqual([]);
    expect(parseListResponse({})).toEqual([]);
    expect(parseListResponse({ results: 'cpu' })).toEqual([]);
  });
});

describe('extractErrorMessage', () => {
  it('reads plain strings and Error messages', () => {
    expect(extractErrorMessage('boom')).toBe('boom');
    expect(extractErrorMessage(new Error('network down'))).toBe('network down');
  });

  it('prefers backend error payloads', () => {
    expect(extractErrorMessage({ data: { error: 'Invalid API key' }, message: 'Request failed' })).toBe(
      'Invalid API key'
    );
    expect(extractErrorMessage({ data: { message: 'Forbidden' } })).toBe('Forbidden');
    expect(extractErrorMessage({ data: 'Bad gateway', message: 'Request failed' })).toBe('Bad gateway');
    expect(extractErrorMessage({ data: {}, message: 'Request failed with status 500' })).toBe(
      'Request failed with status 500'
    );
  });

  it('falls back to a generic message', () => {
    expect(extractErrorMessage(undefined)).toBe('Unknown error');
    expect(extractErrorMessage({})).toBe('Unknown error');
    expect(extractErrorMessage({ data: { error: '' }, message: '' })).toBe('Unknown error');
    expect(extractErrorMessage(42)).toBe('Unknown error');
  });
});

describe('parseScopedTags', () => {
  it('returns the tag map and ignores bad shapes', () => {
    expect(parseScopedTags({ tags: { host: ['a', 1, 'b'], dc: 'x' } })).toEqual({ host: ['a', 'b'], dc: [] });
    expect(parseScopedTags(null)).toEqual({});
    expect(parseScopedTags({ tags: ['a'] })).toEqual({});
  });
});

describe('resolveTimeZone', () => {
  it('maps utc, browser and IANA names', () => {
    expect(resolveTimeZone('utc')).toBe('UTC');
    expect(resolveTimeZone('Asia/Kolkata')).toBe('Asia/Kolkata');
    expect(resolveTimeZone('browser')).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
    expect(resolveTimeZone(undefined)).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
  });
});
