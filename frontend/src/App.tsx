import { useEffect, useState } from 'react';
import { MotionConfig } from 'motion/react';
import { BrowserRouter, Routes, Route } from 'react-router-dom';
import Layout from './components/Layout';
import Connect from './pages/Connect';
import Logs from './pages/Logs';
import Toast from './components/Toast';
import UpdateModal from './modals/UpdateModal';
import { wdttLinkStore, parseWdttUrl } from './lib/utils/wdttLink';
import { toastStore } from './lib/stores/toastStore';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { hydrateTunnel } from './lib/stores/tunnelActions';
import { subscribeTunnelEvents } from './lib/stores/tunnelEvents';

function useWdttPaste() {
  useEffect(() => {
    const handler = (e: ClipboardEvent) => {
      const text = e.clipboardData?.getData('text') ?? '';
      const trimmed = text.trim();
      if (!trimmed.startsWith('qwdtt://') && !trimmed.startsWith('wdtt://')) return;
      const tag = (document.activeElement as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA') return;
      e.preventDefault();
      const link = parseWdttUrl(text.trim());
      if (!link) { toastStore.show('Неверный формат ссылки'); return; }
      wdttLinkStore.set(link);
    };
    document.addEventListener('paste', handler);
    document.body.tabIndex = 0;
    return () => document.removeEventListener('paste', handler);
  }, []);
}

// Обновления ищет Go (раз в час и после сна) и присылает событие update_available:
// таймеры страницы macOS замораживает, пока окно свёрнуто в трей
type UpdateView = { version: string; body: string; url: string; page: string };

function useUpdateChecker() {
  const [updateInfo, setUpdateInfo] = useState<UpdateView | null>(null);

  useEffect(() => {
    const show = (info: { available: boolean; version: string; body: string; url: string; page: string }) => {
      if (info?.available) setUpdateInfo({ version: info.version, body: info.body, url: info.url, page: info.page });
    };
    const off = EventsOn('update_available', (info: unknown) => show(info as Parameters<typeof show>[0]));
    return () => off();
  }, []);

  return { updateInfo, closeUpdate: () => setUpdateInfo(null) };
}

export default function App() {
  useEffect(subscribeTunnelEvents, []);
  useEffect(hydrateTunnel, []);
  useWdttPaste();
  const { updateInfo, closeUpdate } = useUpdateChecker();

  // reducedMotion="user": при «Уменьшить движение» в системе анимации Motion выключаются
  return (
    <MotionConfig reducedMotion="user">
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route path="/" element={<Connect />} />
          <Route path="/logs" element={<Logs />} />
        </Route>
      </Routes>
      <Toast />
      {updateInfo && (
        <UpdateModal
          version={updateInfo.version}
          body={updateInfo.body}
          url={updateInfo.url}
          page={updateInfo.page}
          onClose={closeUpdate}
        />
      )}
    </BrowserRouter>
    </MotionConfig>
  );
}
