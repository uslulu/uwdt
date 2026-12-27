import { logStore } from '../lib/stores/logStore';
import { EventsEmit } from '../../wailsjs/runtime/runtime';
import { installDevMock } from '../lib/devMock';
import { subscribeTunnelEvents } from '../lib/stores/tunnelEvents';
import { sessionClock } from '../lib/stores/statsStore';
import { healthStore, degradedStore } from '../lib/stores/stageStore';
import { beforeEach, expect, it, vi } from 'vitest';
import { Disconnect, GetTunnelView } from '../../wailsjs/go/backend/App';
import { hydrateTunnel, startTunnel, stopTunnel } from '../lib/stores/tunnelActions';
import { tunnelStore } from '../lib/stores/tunnelStore';

vi.mock('../../wailsjs/go/backend/App', () => ({ Disconnect: vi.fn(), GetTunnelView: vi.fn() }));

const snapshot = { id: 1, revision: 1, state: 'idle', connectedAt: 0, health: '', degraded: false, stage: '' };

beforeEach(() => {
  vi.resetAllMocks();
  tunnelStore.set('idle');
});

it('serializes repeated commands and ignores a late failure after cancellation', async () => {
  let reject!: (e: Error) => void;
  const start = vi.fn(() => new Promise<void>((_, fail) => { reject = fail; }));
  const pending = startTunnel(start);
  await Promise.all(Array.from({ length: 100 }, () => startTunnel(start)));
  expect(start).toHaveBeenCalledTimes(1);
  await Promise.all(Array.from({ length: 100 }, () => stopTunnel()));
  expect(Disconnect).toHaveBeenCalledTimes(1);
  await startTunnel(async () => {});
  reject(new Error('old'));
  await pending;
  expect(tunnelStore.get()).toBe('connecting');
});

it.each([true, false, undefined])('checks engine after rejected disconnect, running=%s', async running => {
  tunnelStore.set('connected');
  vi.mocked(Disconnect).mockRejectedValueOnce(new Error('cleanup'));
  if (running === undefined) vi.mocked(GetTunnelView).mockRejectedValueOnce(new Error('offline'));
  else vi.mocked(GetTunnelView).mockResolvedValueOnce({ ...snapshot, state: running ? 'connected' : 'idle' });
  expect(await stopTunnel()).toBe(false);
  expect(tunnelStore.get()).toBe(running === false ? 'idle' : 'unknown');
  if (running !== false) {
    const start = vi.fn();
    await startTunnel(start);
    expect(start).not.toHaveBeenCalled();
    expect(await stopTunnel()).toBe(true);
    expect(tunnelStore.get()).toBe('idle');
  }
});

it('recovers the terminal session ID after RPC rejection before any Wails event', async () => {
  installDevMock();
  const off = subscribeTunnelEvents();
  try {
    tunnelStore.set('connecting');
    vi.mocked(Disconnect).mockRejectedValueOnce(new Error('cleanup'));
    vi.mocked(GetTunnelView).mockResolvedValueOnce({ ...snapshot, id: 12 });
    expect(await stopTunnel()).toBe(false);
    EventsEmit('state_changed', 'connected', 12, 3);
    expect(tunnelStore.get()).toBe('idle');
  } finally { off(); }
});

it('restores a running session and reconciles each stream independently across reload', async () => {
  installDevMock();
  const off = subscribeTunnelEvents();
  let health = '', degraded = false;
  const h = healthStore.subscribe(v => { health = v; });
  const d = degradedStore.subscribe(v => { degraded = v; });
  vi.mocked(GetTunnelView).mockResolvedValueOnce({
    ...snapshot, id: 20, revision: 8, connectedAt: 1234, state: 'connected', health: 'old', degraded: true,
  });
  const dispose = hydrateTunnel();
  try {
    EventsEmit('health', 'new', 20, 10);
    await Promise.resolve();
    expect(tunnelStore.get()).toBe('connected');
    expect(sessionClock.since()).toBe(1234);
    expect(health).toBe('new');
    expect(degraded).toBe(true);
    EventsEmit('health', 'late', 20, 9);
    EventsEmit('degraded', false, 20, 7);
    EventsEmit('state_changed', 'disconnected', 19, 30);
    expect(health).toBe('new');
    expect(degraded).toBe(true);
    expect(tunnelStore.get()).toBe('connected');
    EventsEmit('degraded', false, 20, 9);
    expect(degraded).toBe(false);
    EventsEmit('state_changed', 'disconnected', 20, 11);
  } finally { dispose(); off(); h(); d(); }
});

it('prevents a slow bootstrap from overriding a user action', async () => {
  vi.mocked(GetTunnelView).mockResolvedValueOnce({ ...snapshot, id: 21 });
  const dispose = hydrateTunnel();
  await startTunnel(async () => {});
  expect(tunnelStore.get()).toBe('connecting');
  dispose();
});

it('keeps an unconfirmed disconnect blocked when the entire bridge is offline', async () => {
  installDevMock();
  const off = subscribeTunnelEvents();
  try {
    tunnelStore.set('connecting');
    vi.mocked(Disconnect).mockRejectedValueOnce(new Error('offline'));
    vi.mocked(GetTunnelView).mockRejectedValueOnce(new Error('offline'));
    expect(await stopTunnel()).toBe(false);
    EventsEmit('state_changed', 'connected', 30, 2);
    expect(tunnelStore.get()).toBe('unknown');
    EventsEmit('state_changed', 'disconnected', 30, 3);
    expect(tunnelStore.get()).toBe('idle');
  } finally { off(); }
});

it('keeps raw RPC and event errors out of the copyable log', async () => {
  installDevMock();
  const off = subscribeTunnelEvents();
  try {
    vi.mocked(GetTunnelView).mockResolvedValueOnce({ ...snapshot, id: 501 });
    await startTunnel(async () => { throw new Error('https://example.test/?token=synthetic'); });
    EventsEmit('error', '[WG] synthetic', 502);
    const entries = logStore.getAll();
    expect(entries.filter(entry => entry.level === 'ERROR')).toHaveLength(2);
    expect(JSON.stringify(entries)).not.toContain('synthetic');
  } finally { off(); }
});
