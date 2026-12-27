import type { GetTunnelView } from '../../../wailsjs/go/backend/App';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { logStore, type LogLevel } from './logStore';
import { tunnelStore } from './tunnelStore';
import { statsStore, sessionClock } from './statsStore';
import { stageStore, degradedStore, healthStore } from './stageStore';
import { toastStore } from './toastStore';

// Wails appends the session number after the original payload. Keep the
// watermark through remounts and restore it from Go on full WebView reload.
let latest = 0;
let finished = 0;
const revisions = new Map<string, number>();

function resetIndicators() {
  sessionClock.stop();
  degradedStore.set(false);
  healthStore.set('');
  statsStore.reset();
  stageStore.set('');
}

// The disconnect RPC can resolve before its corresponding event is delivered.
export function finishTunnelEvents(id?: number) {
  if (id !== undefined && Number.isSafeInteger(id) && id > latest) latest = id;
  finished = latest;
  resetIndicators();
}

function accept(id: unknown) {
  // Support older bridges until we see a tagged event.
  if (id === undefined) return latest === 0;
  if (typeof id !== 'number' || !Number.isSafeInteger(id) || id <= finished || id < latest) return false;
  if (id > latest) {
    latest = id;
    revisions.clear();
    resetIndicators();
  }
  return true;
}

// Separate watermarks prevent newer stats from hiding a delayed health warning.
function ordered(id: unknown, key: string, revision: unknown) {
  if (revision !== undefined && (typeof revision !== 'number' || !Number.isSafeInteger(revision) || revision <= 0)) return false;
  if (!accept(id)) return false;
  if (revision === undefined) return !revisions.has(key);
  if (revision <= (revisions.get(key) ?? 0)) return false;
  revisions.set(key, revision);
  return true;
}

export function restoreTunnelView(view: Awaited<ReturnType<typeof GetTunnelView>>) {
  if (view.id < latest) return;
  if (view.state === 'idle') {
    finishTunnelEvents(view.id);
    tunnelStore.set('idle');
    return;
  }
  if (!accept(view.id)) return;
  const restore = (key: string) => {
    if ((revisions.get(key) ?? 0) > view.revision) return false;
    if (view.revision > 0) revisions.set(key, view.revision);
    return true;
  };
  if (restore('state')) {
    if (view.state === 'connected') {
      sessionClock.start(view.connectedAt);
      tunnelStore.set('connected');
    } else {
      tunnelStore.set('connecting');
    }
  }
  if (restore('health')) healthStore.set(view.health);
  if (restore('degraded')) degradedStore.set(view.degraded);
  if (restore('stage') && tunnelStore.get() === 'connecting') stageStore.set(view.stage);
}

function onState(status: unknown) {
  const disconnecting = tunnelStore.get() === 'disconnecting';
  if (status === 'disconnected' || status === 'stopped' || status === 'error') {
    finishTunnelEvents();
    if (!disconnecting) tunnelStore.set('idle');
    logStore.push('INFO', '— Отключено');
    return;
  }
  if (disconnecting || tunnelStore.get() === 'unknown') return;
  if (status === 'connected' || status === 'running') {
    sessionClock.start();
    tunnelStore.set('connected');
    stageStore.set('');
    logStore.push('INFO', '✓ Туннель активен');
  } else if (status === 'connecting' && sessionClock.since() === null) {
    tunnelStore.set('connecting');
    stageStore.set('Запускаю подключение…');
    logStore.clear();
    logStore.push('INFO', '⟳ Подключение...');
  }
}

export function subscribeTunnelEvents() {
  const offs = [
    EventsOn('log', (level: unknown, msg: unknown, id: unknown) => {
      // Settings may also emit application-wide log entries.
      if (id === undefined || accept(id)) logStore.push((level as LogLevel) ?? 'INFO', String(msg ?? ''));
    }),
    EventsOn('error', (msg: unknown, id: unknown) => {
      if (!accept(id)) return;
      const s = String(msg ?? '');
      // Raw RPC errors can contain credentials. Never copy them to the session log.
      logStore.push('ERROR', s.startsWith('Ошибка восстановления сети')
        ? 'Ошибка восстановления сети' : 'Ошибка подключения');
      toastStore.show(s, 5000);
    }),
    EventsOn('state_changed', (status: unknown, id: unknown, revision: unknown) => {
      if (ordered(id, 'state', revision)) onState(status);
    }),
    EventsOn('health', (msg: unknown, id: unknown, revision: unknown) => {
      if (ordered(id, 'health', revision)) healthStore.set(String(msg ?? ''));
    }),
    EventsOn('degraded', (v: unknown, id: unknown, revision: unknown) => {
      if (!ordered(id, 'degraded', revision)) return;
      degradedStore.set(v === true);
      if (v === true) toastStore.show('Нет связи с серверами ВК — проверяю маршруты и восстанавливаю связь', 6000);
    }),
    EventsOn('stage', (text: unknown, id: unknown, revision: unknown) => {
      if (ordered(id, 'stage', revision) && tunnelStore.get() === 'connecting') stageStore.set(String(text ?? ''));
    }),
    EventsOn('captcha_window', (state: unknown, id: unknown) => {
      if (accept(id) && state === 'open') toastStore.show('ВКонтакте просит капчу — решите её в открывшемся окне', 6000);
    }),
    EventsOn('stats', (raw: unknown, id: unknown, revision: unknown) => {
      if (ordered(id, 'stats', revision)) statsStore.push((raw ?? {}) as { active?: number; bytes_up?: number; bytes_down?: number });
    }),
  ];
  return () => offs.forEach(off => off());
}
