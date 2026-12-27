import { useState, useEffect, useRef, useCallback } from 'react';
import { IconSettings2, IconX, IconHeartFilled, IconBug, IconAlertTriangle, IconChevronRight } from '@tabler/icons-react';
import { settingsStore } from '../lib/store';
import type { AppSettings } from '../lib/types';
import { SetAutoStart, GetAutoStart, GetVersion, GenerateReport, GetObfsAccepted, SetObfsAccepted, SetObfsMode, GetExcludes, GetRussiaDirect, VKAccountStatus, LoginVKAccount, LogoutVKAccount } from '../../wailsjs/go/backend/App';
import { directCount } from '../lib/presets';
import Toast from '../components/Toast';
import Excludes from './Excludes';
import './Excludes.css';
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime';
import { toastStore } from '../lib/stores/toastStore';
import './Settings.css';

interface Props {
  onClose: () => void;
}

function SettingsOverlay({ onClose, title, children }: Props & { title: string; children: React.ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog ref={ref} className="st-overlay" aria-label={title} onCancel={onClose}
      onClick={event => { if (event.target === event.currentTarget) onClose(); }}>
      {children}
      <Toast />
    </dialog>
  );
}

export default function Settings({ onClose }: Props) {
  const [settings, setSettings] = useState<AppSettings>(() => settingsStore.get());
  const [version, setVersion] = useState('...');
  const copiedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [showObfsModal, setShowObfsModal] = useState(false);
  const [pendingObfsMode, setPendingObfsMode] = useState<'audio' | 'video'>('audio');
  const [showExcludes, setShowExcludes] = useState(false);
  const [excludeCount, setExcludeCount] = useState(0);
  const [russiaOn, setRussiaOn] = useState(false);
  const [vkAccount, setVKAccount] = useState<string>();
  const [vkAccountBusy, setVKAccountBusy] = useState(false);
  const loadExcludeSummary = () => {
    GetExcludes().then(l => setExcludeCount(directCount(l ?? []))).catch(() => {});
    GetRussiaDirect().then(r => setRussiaOn(!!r?.enabled)).catch(() => {});
  };

  const update = useCallback(<K extends keyof AppSettings>(key: K, value: AppSettings[K]) => {
    setSettings(s => {
      const next = { ...s, [key]: value };
      settingsStore.save(next);
      return next;
    });
  }, []);

  useEffect(() => {
    return () => { if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current); };
  }, []);

  useEffect(() => {
    GetAutoStart().then(v => {
      if (v !== settings.autoStart) update('autoStart', v);
    }).catch(() => { toastStore.show('Не удалось загрузить настройки', 3000); });
    GetObfsAccepted().then(v => {
      update('obfsAccepted', v);
    }).catch(() => {});
    GetVersion().then(setVersion).catch(() => {});
    VKAccountStatus().then(setVKAccount).catch(e => toastStore.show(String(e), 4000));
    loadExcludeSummary();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleReport = async () => {
    try {
      await navigator.clipboard.writeText(await GenerateReport());
    } catch {
      toastStore.show('Не удалось скопировать сводку диагностики');
      return;
    }
    setCopiedReport(true);
    if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current);
    copiedTimerRef.current = setTimeout(() => setCopiedReport(false), 2000);
  };

  const [copiedReport, setCopiedReport] = useState(false);

  const handleObfsClick = async (mode: 'audio' | 'video') => {
    if (settings.obfsAccepted) {
      update('obfsMode', mode);
      await SetObfsMode(mode);
    } else {
      setPendingObfsMode(mode);
      setShowObfsModal(true);
    }
  };

  const handleObfsAccept = async () => {
    try {
      await SetObfsAccepted(true);
      await SetObfsMode(pendingObfsMode);
      update('obfsAccepted', true);
      update('obfsMode', pendingObfsMode);
      setShowObfsModal(false);
    } catch {
      toastStore.show('Не удалось сохранить настройки', 3000);
    }
  };

  const updateVKAccount = async (signOut = false) => {
    setVKAccountBusy(true);
    try {
      await (signOut ? LogoutVKAccount() : LoginVKAccount());
      setVKAccount(await VKAccountStatus());
      toastStore.show(signOut ? 'Сессия VK удалена. Переподключитесь к туннелю.' : 'Аккаунт VK подключён. Переподключитесь к туннелю.', 4000);
    } catch (e) {
      toastStore.show(String(e), 4000);
    } finally {
      setVKAccountBusy(false);
    }
  };

  return (
    <>
      <SettingsOverlay title="Настройки" onClose={onClose}>
        <div className="st-modal" onClick={e => e.stopPropagation()}>
          <div className="st-header">
            <IconSettings2 stroke={2} size={20} />
            <span className="st-title">Настройки</span>
            <button type="button" className="st-close" onClick={onClose} aria-label="Закрыть"><IconX size={18} /></button>
          </div>

          <div className="st-row">
            <span>Запускать при старте</span>
            <button type="button" className={`st-toggle st-toggle--${settings.autoStart ? 'on' : 'off'}`} aria-label={settings.autoStart ? 'Отключить автозапуск' : 'Включить автозапуск'} onClick={() => {
              const next = !settings.autoStart;
              SetAutoStart(next).then(() => update('autoStart',next)).catch(e => toastStore.show(String(e),3000));
            }} />
          </div>

          <div className="st-row">
            <span>Режим обфускации {!settings.obfsAccepted && <span className="st-badge">только latest</span>}</span>
            <div className="st-segment">
              <button type="button" className={`st-seg-btn${settings.obfsMode === 'audio' ? ' st-seg-btn--active' : ''}`} onClick={() => handleObfsClick('audio')}>Audio</button>
              <button type="button" className={`st-seg-btn${settings.obfsMode === 'video' ? ' st-seg-btn--active' : ''}`} onClick={() => handleObfsClick('video')}>Video</button>
            </div>
          </div>

          <div className="st-row">
            <span>Транспорт TURN</span>
            <div className="st-segment">
              <button type="button" className={`st-seg-btn${!settings.turnTcp ? ' st-seg-btn--active' : ''}`} onClick={() => update('turnTcp', false)}>UDP</button>
              <button type="button" className={`st-seg-btn${settings.turnTcp ? ' st-seg-btn--active' : ''}`} onClick={() => update('turnTcp', true)}>TCP</button>
            </div>
          </div>

          {vkAccount && vkAccount !== 'unsupported' && (
            <div className="st-row">
              <span>Аккаунт VK</span>
              <div className="st-segment">
                <button type="button" className="st-seg-btn" disabled={vkAccountBusy} onClick={() => updateVKAccount()}>
                  {vkAccountBusy ? 'Ожидание…' : vkAccount === 'linked' ? 'Войти заново' : 'Войти'}
                </button>
                {vkAccount === 'linked' && (
                  <button type="button" className="st-seg-btn" disabled={vkAccountBusy} onClick={() => updateVKAccount(true)}>Выйти</button>
                )}
              </div>
            </div>
          )}

          <button type="button" className="st-row st-row--link" onClick={() => setShowExcludes(true)}>
            <span>Исключения из туннеля</span>
            <span className="st-row-value">{[russiaOn ? 'Россия' : '', excludeCount > 0 ? String(excludeCount) : ''].filter(Boolean).join(' + ') || 'нет'}<IconChevronRight size={16} /></span>
          </button>

          <div className="st-info">
            <div className="st-info-name">UWDT</div>
            <div className="st-info-ver">v{version}</div>
          </div>

          <div className="st-actions">
            <button type="button" className={`st-action${copiedReport ? ' st-action--copied' : ''}`} onClick={handleReport} title="Скопировать сводку диагностики без текста журнала" aria-live="polite">
              <IconBug size={14} />
              {copiedReport ? 'Скопировано!' : 'Копировать сводку'}
            </button>
          </div>

          <button type="button" className="st-donate" onClick={() => BrowserOpenURL('https://pay.cloudtips.ru/p/1ea077ba')}>
            <IconHeartFilled size={16} />
            Поддержать проект
          </button>
        </div>
      </SettingsOverlay>

      {showExcludes && (
        <Excludes onClose={() => {
          setShowExcludes(false);
          loadExcludeSummary();
        }} />
      )}

      {showObfsModal && (
        <SettingsOverlay title="Режим обфускации" onClose={() => setShowObfsModal(false)}>
          <div className="st-modal st-obfs-modal" onClick={e => e.stopPropagation()}>
            <div className="st-obfs-icon">
              <IconAlertTriangle size={32} />
            </div>
            <div className="st-obfs-title">Режим обфускации</div>
            <div className="st-obfs-text">
              Обфускация поддерживается только на последней версии сервера WDTT.
              При использовании на старых серверах соединение может не состояться.
              Если вы не уверены в совместимости, рекомендуется использовать режим "Audio".
            </div>
            <div className="st-obfs-text st-obfs-disclaimer">
              Разработчик не несёт ответственности за проблемы при использовании на несовместимых серверах.
            </div>
            <div className="st-obfs-actions">
              <button type="button" className="st-obfs-btn st-obfs-btn--cancel" onClick={() => setShowObfsModal(false)}>Отмена</button>
              <button type="button" className="st-obfs-btn st-obfs-btn--accept" onClick={handleObfsAccept}>Принимаю</button>
            </div>
          </div>
        </SettingsOverlay>
      )}
    </>
  );
}
