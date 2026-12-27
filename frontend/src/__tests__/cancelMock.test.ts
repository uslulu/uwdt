import { expect, it, vi } from 'vitest';
import { installDevMock } from '../lib/devMock';
import { Connect, ConnectXray, Disconnect, IsRunning } from '../../wailsjs/go/backend/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';

it('does not simulate successful connections after cancellation', async () => {
  vi.useFakeTimers();
  installDevMock();
  const states: string[] = [];
  const off = EventsOn('state_changed', state => states.push(state));
  try {
    await Connect({ peerAddr: 'example.org', password: '', hashes: [], workers: 1, captchaMode: 'auto', obfsMode: 'audio', turnTcp: false });
    await Disconnect();
    await ConnectXray('vless://synthetic', 'test');
    await Disconnect();
    await vi.advanceTimersByTimeAsync(5000);
    expect(states).toEqual(['connecting', 'stopped', 'connecting', 'stopped']);
    expect(await IsRunning()).toBe(false);
  } finally {
    off();
    vi.useRealTimers();
  }
});
