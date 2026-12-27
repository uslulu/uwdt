import { expect, it, vi } from 'vitest';
import { EventsEmit } from '../../wailsjs/runtime/runtime';
import { installDevMock } from '../lib/devMock';
import { subscribeTunnelEvents, finishTunnelEvents } from '../lib/stores/tunnelEvents';
import { tunnelStore } from '../lib/stores/tunnelStore';
import { degradedStore, healthStore, stageStore } from '../lib/stores/stageStore';
import { sessionClock, statsStore } from '../lib/stores/statsStore';
import { logStore } from '../lib/stores/logStore';
import { toastStore } from '../lib/stores/toastStore';

it('rejects stale Wails events across rapid switches, remounts, and completed sessions', () => {
  installDevMock();
  const toast = vi.spyOn(toastStore, 'show');
  let stage = '', health = '', degraded = false, active = 0;
  let unsubscribe = subscribeTunnelEvents();
  const off = [
    stageStore.subscribe(s => { stage = s; }),
    healthStore.subscribe(s => { health = s; }),
    degradedStore.subscribe(s => { degraded = s; }),
    statsStore.subscribe(s => { active = s?.active ?? 0; }),
  ];
  try {
    EventsEmit('state_changed', 'connecting', 1);
    EventsEmit('state_changed', 'connected', 1);
    EventsEmit('health', 'first session', 1);
    EventsEmit('stats', { active: 10 }, 1);
    expect(active).toBe(10);
    expect(health).toBe('first session');

    // Disconnect returned before delivery of the old terminal event.
    finishTunnelEvents();
    tunnelStore.set('connecting');
    EventsEmit('state_changed', 'disconnected', 1);
    expect(tunnelStore.get()).toBe('connecting');
    expect(active).toBe(0);
    expect(health).toBe('');
    EventsEmit('state_changed', 'connecting', 3);
    EventsEmit('stage', 'new', 3);
    EventsEmit('stage', 'old', 1);
    expect(stage).toBe('new');
    EventsEmit('state_changed', 'connected', 3);
    EventsEmit('stats', { active: 4 }, 3);
    unsubscribe();
    unsubscribe = subscribeTunnelEvents();
    const before = logStore.getAll();
    for (const id of [1, 2, 0, -1, 3.5, '4', Number.MAX_SAFE_INTEGER + 1]) {
      EventsEmit('state_changed', 'disconnected', id);
      EventsEmit('log', 'INFO', 'old', id);
      EventsEmit('error', 'old', id);
      EventsEmit('health', 'stale', id);
      EventsEmit('degraded', true, id);
      EventsEmit('captcha_window', 'open', id);
      EventsEmit('stats', { active: 42 }, id);
    }
    EventsEmit('state_changed', 'disconnected');
    expect(toast).not.toHaveBeenCalled();
    expect(logStore.getAll()).toEqual(before);
    expect(tunnelStore.get()).toBe('connected');
    expect(sessionClock.since()).not.toBeNull();
    expect(active).toBe(4);
    expect(health).toBe('');
    expect(degraded).toBe(false);
    EventsEmit('log', 'INFO', 'settings');
    expect(logStore.getAll().at(-1)?.message).toBe('settings');

    // The next generation may arrive before the previous terminal event.
    EventsEmit('state_changed', 'connecting', 4);
    EventsEmit('state_changed', 'disconnected', 3);
    expect(tunnelStore.get()).toBe('connecting');
    EventsEmit('state_changed', 'connected', 4);
    EventsEmit('state_changed', 'connecting', 4);
    expect(tunnelStore.get()).toBe('connected');
    EventsEmit('state_changed', 'disconnected', 4);
    EventsEmit('state_changed', 'connected', 4);
    EventsEmit('stats', { active: 1 }, 4);
    expect(tunnelStore.get()).toBe('idle');
    expect(sessionClock.since()).toBeNull();
    expect(active).toBe(0);
  } finally {
    unsubscribe();
    off.forEach(f => f());
    toast.mockRestore();
  }
});

it('ignores a cancelled session even when the disconnect RPC arrived before its first event', async () => {
  vi.resetModules();
  const { installDevMock } = await import('../lib/devMock');
  const { subscribeTunnelEvents, finishTunnelEvents } = await import('../lib/stores/tunnelEvents');
  const { tunnelStore } = await import('../lib/stores/tunnelStore');
  installDevMock();
  const off = subscribeTunnelEvents();
  try {
    finishTunnelEvents(21);
    tunnelStore.set('idle');
    EventsEmit('state_changed', 'connecting', 21);
    EventsEmit('state_changed', 'connected', 21);
    expect(tunnelStore.get()).toBe('idle');
    EventsEmit('state_changed', 'connecting', 22);
    EventsEmit('state_changed', 'disconnected', 21);
    expect(tunnelStore.get()).toBe('connecting');
    EventsEmit('state_changed', 'disconnected', 22);
  } finally {
    off();
  }
});
