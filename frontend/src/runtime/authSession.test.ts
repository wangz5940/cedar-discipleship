import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearAccessToken, getAccessToken, refreshAccessSession, setAccessToken } from './authSession';

describe('shared session refresh', () => {
  beforeEach(() => {
    clearAccessToken();
    vi.stubGlobal('document', { cookie: 'agp_csrf=csrf-value' });
  });
  afterEach(() => vi.unstubAllGlobals());

  it('shares one refresh between parallel consumers', async () => {
    const fetch = vi.fn().mockResolvedValue(Response.json({ token: 'renewed', user: { id: 1 } }));
    vi.stubGlobal('fetch', fetch);
    const logID = '0123456789abcdef0123456789abcdef';
    const first = refreshAccessSession(logID);
    const second = refreshAccessSession(logID);
    expect(first).toBe(second);
    await expect(first).resolves.toEqual({ token: 'renewed', user: { id: 1 } });
    expect(fetch).toHaveBeenCalledOnce();
    expect(fetch.mock.calls[0][1].headers).toEqual({
      'X-CSRF-Token': 'csrf-value',
      'X-Log-ID': logID,
    });
    expect(getAccessToken()).toBe('renewed');
  });

  it('reuses a completed entry refresh once without sending a second request', async () => {
    vi.resetModules();
    const { prepareInitialSession, takePreparedSession } = await import('./authSession');
    const fetch = vi.fn().mockResolvedValue(Response.json({ token: 'prepared', user: { id: 1, current_group_id: 2 } }));
    vi.stubGlobal('fetch', fetch);
    const prepared = prepareInitialSession();
    expect(prepareInitialSession()).toBe(prepared);
    await prepared;
    expect(takePreparedSession()).toBe(prepared);
    expect(takePreparedSession()).toBeNull();
    expect(fetch).toHaveBeenCalledOnce();
    await expect(prepareInitialSession()).resolves.toBeNull();
    expect(fetch).toHaveBeenCalledOnce();
  });

  it.each(['logout', 'switch'] as const)('does not restore a prepared entry after %s', async (transition) => {
    vi.resetModules();
    const { prepareInitialSession, takePreparedSession, clearAccessToken, setAccessToken, getAccessToken } = await import('./authSession');
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ token: 'prepared', user: { id: 1 } })));
    await prepareInitialSession();
    if (transition === 'logout') clearAccessToken();
    else setAccessToken('new-group');
    expect(takePreparedSession()).toBeNull();
    expect(getAccessToken()).toBe(transition === 'logout' ? '' : 'new-group');
  });

  it.each([404, 409])('uses normal refresh when resume returns %s', async (status) => {
    vi.resetModules();
    const { restoreInitialSession, renewInitialSession } = await import('./authSession');
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ error: 'refresh_required' }, { status }))
      .mockResolvedValueOnce(Response.json({ token: 'renewed', user: { id: 1 } }));
    vi.stubGlobal('fetch', fetch);
    await expect(restoreInitialSession()).resolves.toEqual({ token: 'renewed', user: { id: 1 } });
    expect(fetch.mock.calls.map(([path]) => path)).toEqual(['/api/auth/resume', '/api/auth/refresh']);
    await renewInitialSession();
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each([
    ['logout', 200], ['switch', 200], ['logout', 401], ['switch', 401],
  ] as const)('discards an in-flight resume after %s (status %s)', async (transition, status) => {
    vi.resetModules();
    const { restoreInitialSession, renewInitialSession, clearAccessToken, setAccessToken, getAccessToken } = await import('./authSession');
    let release!: (response: Response) => void;
    const fetch = vi.fn(() => new Promise<Response>(resolve => { release = resolve; }));
    vi.stubGlobal('fetch', fetch);
    const pending = restoreInitialSession();
    if (transition === 'logout') clearAccessToken();
    else setAccessToken('new-group');
    release(Response.json({ token: 'old-group', user: { id: 1 } }, { status }));
    await expect(pending).resolves.toBeNull();
    expect(getAccessToken()).toBe(transition === 'logout' ? '' : 'new-group');
    await renewInitialSession();
    expect(fetch).toHaveBeenCalledOnce();
  });

  it('keeps the read-only access token when optional renewal fails', async () => {
    vi.resetModules();
    const { restoreInitialSession, renewInitialSession, getAccessToken } = await import('./authSession');
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ token: 'initial', user: { id: 1 } }))
      .mockRejectedValueOnce(new Error('renewal unavailable'));
    vi.stubGlobal('fetch', fetch);
    await restoreInitialSession();
    await expect(renewInitialSession()).resolves.toBeUndefined();
    expect(getAccessToken()).toBe('initial');
    expect(fetch.mock.calls[1][0]).toBe('/api/auth/renew');
    await renewInitialSession();
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each(['logout', 'switch'] as const)('cancels optional renewal on %s without replacing identity', async (transition) => {
    vi.resetModules();
    const { restoreInitialSession, renewInitialSession, clearAccessToken, setAccessToken, getAccessToken } = await import('./authSession');
    let release!: (response: Response) => void;
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ token: 'initial', user: { id: 1 } }))
      .mockImplementationOnce(() => new Promise<Response>(resolve => { release = resolve; }));
    vi.stubGlobal('fetch', fetch);
    await restoreInitialSession();
    const pending = renewInitialSession();
    if (transition === 'logout') clearAccessToken();
    else setAccessToken('new-group');
    expect(fetch.mock.calls[1][1].signal.aborted).toBe(true);
    release(Response.json({ token: 'old-group', user: { id: 1 } }));
    await pending;
    expect(getAccessToken()).toBe(transition === 'logout' ? '' : 'new-group');
  });

  it.each(['logout', 'switch'] as const)('discards a late refresh after %s', async (action) => {
    let resolve!: (response: Response) => void;
    let started!: () => void;
    const ready = new Promise<void>((done) => { started = done; });
    vi.stubGlobal('fetch', vi.fn(() => {
      started();
      return new Promise<Response>((done) => { resolve = done; });
    }));
    const pending = refreshAccessSession();
    await ready;
    if (action === 'logout') clearAccessToken();
    else setAccessToken('new-group');
    resolve(Response.json({ token: 'old-group', user: { id: 1 } }));
    await expect(pending).resolves.toBeNull();
    expect(getAccessToken()).toBe(action === 'logout' ? '' : 'new-group');
  });

  it('clears a failed refresh and permits a later retry', async () => {
    setAccessToken('expired');
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(Response.json({}, { status: 401 }))
      .mockResolvedValueOnce(Response.json({ token: 'valid' })));
    await expect(refreshAccessSession()).resolves.toBeNull();
    expect(getAccessToken()).toBe('');
    await expect(refreshAccessSession()).resolves.toEqual({ token: 'valid' });
  });
});
