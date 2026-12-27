import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import Logs from '../pages/Logs';
import { logStore } from '../lib/stores/logStore';

vi.mock('../../wailsjs/go/backend/App', () => ({ GenerateReport: async () => 'summary' }));

it('copies the diagnostic summary without visible log messages', async () => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
  const host = document.createElement('div');
  const root = createRoot(host);
  try {
    logStore.push('INFO', 'synthetic secret');
    await act(async () => root.render(<Logs />));
    expect(host.textContent).toContain('synthetic secret');
    const copy = host.querySelector<HTMLButtonElement>('[aria-label="Копировать сводку диагностики"]');
    await act(async () => copy!.click());
    expect(write.mock.calls).toEqual([['summary']]);
  } finally {
    await act(async () => root.unmount());
    logStore.clear();
    write.mockRestore();
    vi.unstubAllGlobals();
  }
});
