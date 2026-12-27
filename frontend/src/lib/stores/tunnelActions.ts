import { Disconnect, GetTunnelView } from '../../../wailsjs/go/backend/App';
import { finishTunnelEvents, restoreTunnelView } from './tunnelEvents';
import { tunnelStore } from './tunnelStore';
import { logStore } from './logStore';
import { toastStore } from './toastStore';

// The generation survives navigation to the log page while the RPC is pending.
let generation = 0;

export function hydrateTunnel() {
  const attempt = generation;
  let disposed = false;
  void GetTunnelView().then(view => {
    if (!disposed && generation === attempt && tunnelStore.get() !== 'disconnecting') restoreTunnelView(view);
  }).catch(() => {
    if (!disposed && generation === attempt && tunnelStore.get() === 'idle') tunnelStore.set('unknown');
  });
  return () => { disposed = true; };
}

export async function startTunnel(start: () => Promise<void>) {
  if (tunnelStore.get() !== 'idle') return;
  const attempt = ++generation;
  tunnelStore.set('connecting');
  logStore.clear();
  try {
    await start();
  } catch (error) {
    if (generation !== attempt || tunnelStore.get() !== 'connecting') return;
    const message = error instanceof Error ? error.message : String(error);
    logStore.push('ERROR', 'Не удалось запустить подключение');
    toastStore.show(message, 6000);
    try {
      const view = await GetTunnelView();
      if (generation === attempt) restoreTunnelView(view);
    } catch {
      if (generation === attempt && tunnelStore.get() === 'connecting') tunnelStore.set('unknown');
    }
  }
}

export async function stopTunnel() {
  const state = tunnelStore.get();
  if (state === 'idle' || state === 'disconnecting') return false;
  ++generation;
  tunnelStore.set('disconnecting');
  try {
    const stoppedSession = await Disconnect();
    finishTunnelEvents(stoppedSession);
    tunnelStore.set('idle');
    return true;
  } catch (error) {
    // Cleanup can fail after the engine has stopped. A broken bridge can also
    // leave the engine running. In neither case should a server switch proceed.
    let stopped: number | undefined;
    try {
      const view = await GetTunnelView();
      if (view.state === 'idle') stopped = view.id;
    } catch { /* bridge unavailable */ }
    if (stopped !== undefined) finishTunnelEvents(stopped);
    tunnelStore.set(stopped !== undefined ? 'idle' : 'unknown');
    toastStore.show(`Ошибка отключения: ${String(error)}`, 6000);
    return false;
  }
}
