import { useState, useEffect, useRef } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import NumberFlow, { NumberFlowGroup } from '@number-flow/react';
import type React from 'react';
import {
  IconCloverFilled, IconPlus, IconChevronUp, IconPencil,
  IconFlameFilled, IconShieldFilled, IconLayoutGridFilled, IconCloudFilled, IconBrandSpeedtest,
  IconStarFilled, IconHeartFilled, IconBoltFilled, IconRocket,
  IconCrownFilled, IconDiamondFilled, IconLeafFilled, IconSnowflake,
  IconServer, IconGlobe, IconLockFilled, IconWifi, IconTrash, IconRefresh, IconBrandVk, IconListDetails,
} from '@tabler/icons-react';
import AddServer from '../modals/Add-server';
import Excludes from '../modals/Excludes';
import { directSummary } from '../lib/presets';
import EditServer from '../modals/Edit-server';
import { serverStore, settingsStore } from '../lib/store';
import { tunnelStore } from '../lib/stores/tunnelStore';
import { toastStore } from '../lib/stores/toastStore';
import { startTunnel, stopTunnel } from '../lib/stores/tunnelActions';
import { wdttLinkStore } from '../lib/utils/wdttLink';
import { CreateProfile } from '../../wailsjs/go/backend/App';
import type { Server, TunnelState } from '../lib/types';
import { Connect as WailsConnect, ListProfiles, ConnectXray, FetchSubscription, PingServers, CancelPings, RuleStatus, GetExcludes, GetRussiaDirect } from '../../wailsjs/go/backend/App';
import type { backend } from '../../wailsjs/go/models';
import Bubble from '../components/Bubble';
import { statsStore, formatRate, formatDuration, sessionClock, type TunnelStats } from '../lib/stores/statsStore';
import { stageStore, degradedStore, healthStore } from '../lib/stores/stageStore';
import { IconArrowDown, IconArrowUp, IconPlugConnected, IconClock } from '@tabler/icons-react';
import './Connect.css';

const SERVER_ICONS: { key: string; render: (size: number) => React.ReactNode }[] = [
  { key: 'clover',     render: s => <IconCloverFilled size={s} /> },
  { key: 'flame',      render: s => <IconFlameFilled size={s} /> },
  { key: 'shield',     render: s => <IconShieldFilled size={s} /> },
  { key: 'grid',       render: s => <IconLayoutGridFilled size={s} /> },
  { key: 'cloud',      render: s => <IconCloudFilled size={s} /> },
  { key: 'speed',      render: s => <IconBrandSpeedtest size={s} stroke={2} /> },
  { key: 'star',       render: s => <IconStarFilled size={s} /> },
  { key: 'heart',      render: s => <IconHeartFilled size={s} /> },
  { key: 'bolt',       render: s => <IconBoltFilled size={s} /> },
  { key: 'rocket',     render: s => <IconRocket size={s} stroke={2} /> },
  { key: 'crown',      render: s => <IconCrownFilled size={s} /> },
  { key: 'diamond',    render: s => <IconDiamondFilled size={s} /> },
  { key: 'leaf',       render: s => <IconLeafFilled size={s} /> },
  { key: 'snowflake',  render: s => <IconSnowflake size={s} stroke={2} /> },
  { key: 'server',     render: s => <IconServer size={s} stroke={2} /> },
  { key: 'globe',      render: s => <IconGlobe size={s} stroke={2} /> },
  { key: 'lock',       render: s => <IconLockFilled size={s} /> },
  { key: 'wifi',       render: s => <IconWifi size={s} stroke={2} /> },
  { key: 'flag-ru',    render: s => <img src="/flags/ru.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-us',    render: s => <img src="/flags/us.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-de',    render: s => <img src="/flags/de.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-nl',    render: s => <img src="/flags/nl.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-fi',    render: s => <img src="/flags/fi.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-fr',    render: s => <img src="/flags/fr.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-gb',    render: s => <img src="/flags/gb.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-jp',    render: s => <img src="/flags/jp.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-pl',    render: s => <img src="/flags/pl.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-se',    render: s => <img src="/flags/se.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-ch',    render: s => <img src="/flags/ch.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-lt',    render: s => <img src="/flags/lt.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-lv',    render: s => <img src="/flags/lv.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-ee',    render: s => <img src="/flags/ee.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-cz',    render: s => <img src="/flags/cz.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-at',    render: s => <img src="/flags/at.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-ca',    render: s => <img src="/flags/ca.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-au',    render: s => <img src="/flags/au.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-sg',    render: s => <img src="/flags/sg.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-hk',    render: s => <img src="/flags/hk.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-tr',    render: s => <img src="/flags/tr.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
  { key: 'flag-kz',    render: s => <img src="/flags/kz.svg" alt="" width={s} height={s * 0.67} style={{ objectFit: 'cover', borderRadius: 2 }} /> },
];

function ServerIcon({ iconKey, size }: { iconKey?: string; size: number }) {
  const entry = SERVER_ICONS.find(i => i.key === (iconKey ?? 'clover')) ?? SERVER_ICONS[0];
  return <>{entry.render(size)}</>;
}

const TUNNEL_LABEL: Record<TunnelState, string> = {
  unknown: 'Повторить отключение',
  idle: 'Подключить',
  connecting: 'Отменить подключение',
  connected: 'Отключить',
  disconnecting: 'Отключение...',
};

const STATUS_TITLE: Record<TunnelState, string> = {
  unknown: 'Отключение не подтверждено',
  idle: 'Не подключено',
  connecting: 'Подключение…',
  connected: 'Подключено',
  disconnecting: 'Отключение…',
};

// Волны вокруг пузыря: частые — пока подключаемся, редкие и спокойные — когда подключено
function Ripples({ state }: { state: TunnelState }) {
  const active = state === 'connecting' || state === 'connected';
  const fast = state === 'connecting';
  return (
    <AnimatePresence>
      {active && (
        <motion.span key={fast ? 'fast' : 'slow'} className="ripples" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.5 }}>
          {[0, 1, 2].slice(0, fast ? 3 : 2).map(i => (
            <motion.span
              key={i}
              className="ripple"
              initial={{ scale: 1, opacity: 0 }}
              animate={{ scale: fast ? 1.55 : 1.4, opacity: [0, fast ? 0.45 : 0.28, 0] }}
              transition={{ duration: fast ? 1.8 : 4, repeat: Infinity, delay: i * (fast ? 0.6 : 2), ease: 'easeOut' }}
            />
          ))}
        </motion.span>
      )}
    </AnimatePresence>
  );
}

function PowerButton({ tunnelState, linkFlash, selected, onTunnel }: {
  tunnelState: TunnelState; linkFlash: boolean; selected: Server | null; onTunnel: () => void;
}) {
  return (
    <button
      type="button"
      className={`power-btn${linkFlash ? ' power-btn--flash' : ''}${selected?.kind === 'xray' ? ' power-btn--sub' : ''}`}
      onClick={onTunnel}
      disabled={(!selected && tunnelState === 'idle') || tunnelState === 'disconnecting'}
      title={selected || tunnelState !== 'idle' ? TUNNEL_LABEL[tunnelState] : 'Добавьте сервер'}
      aria-label={selected || tunnelState !== 'idle' ? TUNNEL_LABEL[tunnelState] : 'Добавьте сервер'}
    >
      <Ripples state={tunnelState} />
      <Bubble state={tunnelState} />
    </button>
  );
}

// Часы подключения обновляются раз в секунду, пока карточка на экране
function useSessionDuration(active: boolean) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [active]);
  const since = sessionClock.since();
  return active && since != null ? formatDuration(now - since) : '0:00';
}

const TRANSPORT_LABEL: Record<string, string> = { tcp: 'TCP', raw: 'TCP', xhttp: 'xHTTP', splithttp: 'xHTTP', grpc: 'gRPC', ws: 'WS' };

// Скорость перекатывающимися цифрами: до 10 Мбит/с — с десятыми
function Rate({ bps }: { bps: number }) {
  const { unit } = formatRate(bps);
  const mbit = unit === 'Мбит/с';
  const v = mbit ? bps / 1e6 : bps / 1e3;
  const digits = mbit && v < 10 ? 1 : 0;
  return (
    <span className="stat-value">
      {!mbit && bps > 0 && v < 1 ? '<1' : <NumberFlow value={Number(v.toFixed(digits))} format={{ minimumFractionDigits: digits, maximumFractionDigits: digits }} />}
      {' '}<small>{unit}</small>
    </span>
  );
}

// «В сети» — секунды перекатываются, как на табло
function Duration({ text }: { text: string }) {
  const parts = text.split(':').map(Number);
  if (parts.some(Number.isNaN)) return <span className="stat-value">{text}</span>;
  return (
    <span className="stat-value">
      <NumberFlowGroup>
        {parts.map((p, i) => (
          <span key={i}>
            {i > 0 && ':'}
            <NumberFlow value={p} format={{ minimumIntegerDigits: i === 0 ? 1 : 2 }} trend={1} />
          </span>
        ))}
      </NumberFlowGroup>
    </span>
  );
}

function StatsCard({ stats, active, transport }: { stats: TunnelStats | null; active: boolean; transport?: string }) {
  const duration = useSessionDuration(active);
  return (
    <div className="stats-card">
      <div className="stat">
        <span className="stat-label"><IconClock size={14} stroke={2.2} />В сети</span>
        <Duration text={duration} />
      </div>
      <div className="stat">
        <span className="stat-label"><IconArrowDown size={14} stroke={2.4} />Скачивание</span>
        <Rate bps={stats?.downBps ?? 0} />
      </div>
      <div className="stat">
        <span className="stat-label"><IconArrowUp size={14} stroke={2.4} />Отдача</span>
        <Rate bps={stats?.upBps ?? 0} />
      </div>
      <div className="stat">
        {transport ? (
          <>
            <span className="stat-label"><IconPlugConnected size={14} stroke={2.2} />Протокол</span>
            <span className="stat-value">{TRANSPORT_LABEL[transport] ?? transport}</span>
          </>
        ) : (
          <>
            <span className="stat-label"><IconPlugConnected size={14} stroke={2.2} />Каналы</span>
            <span className="stat-value">{stats?.active ?? '—'}</span>
          </>
        )}
      </div>
    </div>
  );
}

// Список серверов по разделам: VK TURN отдельно, каждая подписка — своим разделом
type ServerGroup = { key: string; kind: 'turn' | 'sub'; title: string; url?: string; updated?: number; items: Server[] };

function groupServers(servers: Server[]): ServerGroup[] {
  const groups: ServerGroup[] = [];
  const turn = servers.filter(s => s.kind !== 'xray');
  if (turn.length > 0) groups.push({ key: 'turn', kind: 'turn', title: 'VK TURN', items: turn });
  for (const s of servers) {
    if (s.kind !== 'xray') continue;
    const key = s.subUrl ?? 'vless';
    let g = groups.find(x => x.key === key);
    if (!g) {
      g = { key, kind: 'sub', title: s.group || 'Серверы VLESS', url: s.subUrl, updated: s.subUpdated, items: [] };
      groups.push(g);
    }
    g.items.push(s);
  }
  return groups;
}

const plural = (n: number, one: string, few: string, many: string) => {
  const m10 = n % 10, m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return one;
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
  return many;
};
const serversCount = (n: number) => `${n} ${plural(n, 'сервер', 'сервера', 'серверов')}`;

// Сегодня — время, раньше — дата: подпись раздела должна помещаться в строку
const fmtDate = (t?: number) => {
  if (!t) return '';
  const d = new Date(t);
  return d.toDateString() === new Date().toDateString()
    ? 'в ' + d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
    : d.toLocaleDateString('ru-RU', { day: 'numeric', month: 'short' });
};

// Задержка до сервера подписки: зелёная/жёлтая/красная пилюля
function PingBadge({ ms, pinging }: { ms?: number; pinging: boolean }) {
  if (ms === undefined) return pinging ? <span className="ping ping--wait">…</span> : null;
  if (ms < 0) return <span className="ping ping--dead" title="Сервер не ответил">нет ответа</span>;
  const cls = ms < 400 ? 'good' : ms < 900 ? 'mid' : 'slow';
  return (
    <motion.span className={`ping ping--${cls}`} title="Задержка запроса через сервер" initial={{ opacity: 0, scale: 0.85 }} animate={{ opacity: 1, scale: 1 }} transition={{ type: 'spring', stiffness: 380, damping: 24 }}>
      <NumberFlow value={ms} /> мс
    </motion.span>
  );
}

// Метка способа подключения на нижней панели
const modeLabel = (s: Server) => (s.kind === 'xray' ? 'Xray · VLESS' : 'WireGuard · VK TURN');

// Keep the original profile name for editing and matching subscriptions.
function selectorName({ icon, name }: Server) {
  const country = icon?.match(/^flag-([a-z]{2})$/)?.[1];
  if (!country) return name;
  const flag = Array.from(country, c => String.fromCodePoint(0x1f1e6 + c.charCodeAt(0) - 97)).join('');
  return name.startsWith(flag) ? name.slice(flag.length).trimStart() || name : name;
}

function ServerSelector({ servers, selected, listOpen, onToggleList, onSelect, onIconClick, onEdit, onRemove, pings, pinging, busySub, onRefreshSub, onDeleteSub }: {
  servers: Server[]; selected: Server | null; listOpen: boolean;
  onToggleList: () => void; onSelect: (s: Server) => void;
  onIconClick: (e: React.MouseEvent, s: Server) => void; onEdit: (s: Server) => void;
  onRemove: (s: Server) => void;
  pings: Record<string, number>; pinging: boolean; busySub: string | null;
  onRefreshSub: (url: string) => void; onDeleteSub: (g: ServerGroup) => void;
}) {
  return (
    <div className="status-bar">
      <AnimatePresence>
      {listOpen && servers.length > 0 && (
        <motion.div
          className="server-list"
          initial={{ opacity: 0, y: 14, scale: 0.98 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          exit={{ opacity: 0, y: 10, scale: 0.98 }}
          transition={{ type: 'spring', stiffness: 420, damping: 34 }}
          style={{ transformOrigin: 'bottom center' }}
        >
          {groupServers(servers).map(g => (
            <section key={g.key} className={`server-section server-section--${g.kind}`}>
              <div className="ss-head">
                <span className="ss-icon">{g.kind === 'turn' ? <IconBrandVk size={16} stroke={2} /> : <IconListDetails size={16} stroke={2} />}</span>
                <span className="ss-text">
                  <span className="ss-title" title={g.title}>{g.title}</span>
                  <span className="ss-sub">
                    {g.kind === 'turn' ? `Звонки ВК · ${serversCount(g.items.length)}` : `Подписка · ${serversCount(g.items.length)}${g.updated ? ` · обновлена ${fmtDate(g.updated)}` : ''}`}
                  </span>
                </span>
                {g.kind === 'sub' && g.url && (
                  <>
                    <button type="button" className={`ss-btn${busySub === g.url ? ' ss-btn--spin' : ''}`} onClick={() => onRefreshSub(g.url!)} disabled={busySub === g.url} title="Обновить подписку и пинг" aria-label="Обновить подписку">
                      <IconRefresh size={15} stroke={2} />
                    </button>
                    <button type="button" className="ss-btn ss-btn--danger" disabled={busySub === g.url} onClick={() => onDeleteSub(g)} title="Удалить подписку" aria-label="Удалить подписку">
                      <IconTrash size={15} stroke={2} />
                    </button>
                  </>
                )}
              </div>
              {g.items.map(s => (
                <div
                  key={s.id}
                  className={`server-item${s.id === selected?.id ? ' server-item--active' : ''}`}
                >
                  <button type="button" className="server-icon-btn" onClick={(e) => { e.stopPropagation(); onIconClick(e, s); }} aria-label={`Выбрать иконку для ${s.name}`}>
                    <ServerIcon iconKey={s.icon} size={20} />
                  </button>
                  <button type="button" className="server-select" aria-pressed={s.id === selected?.id} onClick={() => onSelect(s)}>
                    <span className="status-name" title={s.name}>{selectorName(s)}</span>
                    {s.kind === 'xray' && <PingBadge ms={s.link ? pings[s.link] : undefined} pinging={pinging} />}
                  </button>
                  {s.kind === 'xray' ? (
                    <button type="button" className="server-edit-btn" onClick={(e) => { e.stopPropagation(); onRemove(s); }} aria-label={`Удалить сервер ${s.name}`}>
                      <IconTrash size={15} stroke={2} />
                    </button>
                  ) : (
                    <button type="button" className="server-edit-btn" onClick={(e) => { e.stopPropagation(); onEdit(s); }} aria-label={`Редактировать сервер ${s.name}`}>
                      <IconPencil size={15} stroke={2} />
                    </button>
                  )}
                </div>
              ))}
            </section>
          ))}
        </motion.div>
      )}
      </AnimatePresence>

      <button type="button" className="status-server" aria-expanded={listOpen && servers.length > 0} onClick={onToggleList}>
        <ServerIcon iconKey={selected?.icon} size={20} />
        <span className="status-name" title={selected?.name}>{selected ? selectorName(selected) : 'Нет серверов'}</span>
        {selected && <span className={`mode-chip mode-chip--${selected.kind === 'xray' ? 'sub' : 'turn'}`}>{modeLabel(selected)}</span>}
        <IconChevronUp
          size={16}
          style={{ transform: listOpen ? 'rotate(0deg)' : 'rotate(180deg)', transition: 'transform 0.2s' }}
        />
      </button>
    </div>
  );
}

function IconPicker({ iconMenu, onPick, onClose }: {
  iconMenu: { server: Server; x: number; y: number };
  onPick: (key: string) => void; onClose: () => void;
}) {
  return (
    <>
      <button type="button" aria-label="Закрыть" className="icon-picker-backdrop" onClick={onClose} />
      <div
        className="icon-picker"
        style={{
          left: Math.min(iconMenu.x, window.innerWidth - 256),
          top: iconMenu.y,
        }}
      >
        {SERVER_ICONS.map(ic => (
          <button
            type="button"
            key={ic.key}
            className={`icon-picker-btn${(iconMenu.server.icon ?? 'clover') === ic.key ? ' icon-picker-btn--active' : ''}`}
            onClick={() => onPick(ic.key)}
            title={ic.key}
          >
            {ic.render(18)}
          </button>
        ))}
      </div>
    </>
  );
}

export default function Connect() {
  const [servers, setServers] = useState<Server[]>(() => serverStore.getAll());
  const [selected, setSelected] = useState<Server | null>(() => {
    const all = serverStore.getAll();
    if (all.length === 0) return null;
    const lastId = serverStore.getLastSelectedId();
    return all.find(s => s.id === lastId) ?? all[0];
  });
  const [listOpen, setListOpen] = useState(false);

  useEffect(() => {
    let live = true;
    ListProfiles().then(async profiles => {
      if (!live || !profiles) return;
      const existing = serverStore.getAll();
      let changed = false;
      for (const [name, p] of Object.entries(profiles)) {
        const host = p.peer || '';
        if (!host) continue;
        const stored = existing.find(s => s.kind !== 'xray' && (s.name === name || s.host === host));
        if (stored) {
          if (p.workers && stored.power !== p.workers) {
            await serverStore.update({ ...stored, power: p.workers });
            changed = true;
          }
          continue;
        }
        const h4: [string,string,string,string] = [p.hashes?.[0]??'', p.hashes?.[1]??'', p.hashes?.[2]??'', p.hashes?.[3]??''];
        await serverStore.add({ name, host, password: p.password ?? '', hashes: h4, power: p.workers });
        changed = true;
      }
      if (changed) {
        setServers(serverStore.getAll());
        const all = serverStore.getAll();
        if (all.length > 0) setSelected(prev => prev ?? all[0]);
      }

    }).catch(() => {});
    return () => { live = false; };
  }, []);

  // tunnelState из глобального store — переживает смену роута
  const [tunnelState, setTunnelState] = useState<TunnelState>(() => tunnelStore.get());
  useEffect(() => tunnelStore.subscribe(setTunnelState), []);
  const [stats, setStats] = useState<TunnelStats | null>(null);
  useEffect(() => statsStore.subscribe(setStats), []);
  const [stage, setStage] = useState('');
  useEffect(() => stageStore.subscribe(setStage), []);
  const [health, setHealth] = useState('');
  useEffect(() => healthStore.subscribe(setHealth), []);
  const [degraded, setDegraded] = useState(false);
  useEffect(() => degradedStore.subscribe(setDegraded), []);
  const shownState: TunnelState = tunnelState === 'connected' && degraded ? 'connecting' : tunnelState;


  const selectedRef = useRef(selected);


  useEffect(() => {
    selectedRef.current = selected;

  });

  useEffect(() => {
    serverStore.setLastSelectedId(selected?.id ?? null);
  }, [selected?.id]);

  const [addServerOpen, setAddServerOpen] = useState(false);
  const addOpener = useRef<HTMLButtonElement | null>(null);
  function openAdd(event: React.MouseEvent<HTMLButtonElement>) {
    addOpener.current = event.currentTarget;
    setAddServerOpen(true);
  }
  useEffect(() => {
    if (addServerOpen || !addOpener.current) return;
    const opener = addOpener.current;
    addOpener.current = null;
    if (opener.isConnected) opener.focus();
    else document.querySelector<HTMLButtonElement>('.power-btn')?.focus();
  }, [addServerOpen]);
  const [rulesOpen,setRulesOpen] = useState(false);
  const [ruleState,setRuleState]=useState('');
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    let pending = false;
    async function poll() {
      if (!live || pending || document.hidden) return;
      pending = true;
      clearTimeout(timer);
      try {
        const status = await RuleStatus();
        if (live) setRuleState(status);
      } catch {
        if (live) setRuleState('Состояние неизвестно');
      } finally {
        pending = false;
        if (live && tunnelState !== 'idle' && !document.hidden) timer = setTimeout(poll, 1500);
      }
    }
    document.addEventListener('visibilitychange', poll);
    void poll();
    return () => {
      live = false;
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', poll);
    };
  },[tunnelState]);
  const [clock, setClock] = useState(Date.now);
  useEffect(() => {
    if (tunnelState !== 'connected') return;
    const tick = () => setClock(Date.now());
    const timer = setInterval(tick, 3000);
    window.addEventListener('focus', tick);
    return () => { clearInterval(timer); window.removeEventListener('focus', tick); };
  }, [tunnelState]);
  const recentTraffic = stats && stats.active > 0 && stats.receivedAt > 0 && clock - stats.receivedAt < 15000;
  const unknown = health.toLowerCase().includes('не удалось');
  const dnsWarning = tunnelState === 'connected' && ruleState.startsWith('Ошибка DNS');
  const recoveryFailed = ruleState.startsWith('Ошибка восстановления сети');
  const title = recoveryFailed ? 'Восстановление сети не подтверждено'
    : tunnelState !== 'connected' ? STATUS_TITLE[tunnelState]
    : dnsWarning ? 'DNS туннеля не подтверждён'
    : unknown ? 'Состояние сети неизвестно'
    : degraded ? 'Восстановление связи'
    : recentTraffic ? 'Подключено' : 'Туннель включён';
  const chipState = recoveryFailed || dnsWarning || tunnelState === 'unknown' || (unknown && tunnelState === 'connected') ? 'warning'
    : title === 'Подключено' ? 'connected'
    : shownState === 'connecting' || shownState === 'disconnecting' ? shownState : 'idle';
  const ruleError = ruleState.startsWith('Ошибка');
  const ruleLabel = ruleError ? 'Ошибка · подробнее'
    : tunnelState === 'idle' ? ''
    : ruleState.startsWith('Нет IPv4') ? 'Часть правил не применена' : ruleState;
  const [summary,setSummary] = useState('Исключения из туннеля');
  useEffect(() => {
    let revision = 0;
    function load() {
      const id = ++revision;
      Promise.all([GetExcludes(),GetRussiaDirect()]).then(([entries,ru]) => {
        if (id !== revision) return;
        setSummary(directSummary(entries ?? [],ru.enabled));
      }).catch(() => {});
    }
    load(); window.addEventListener('direct-rules-changed',load);
    return () => {++revision;window.removeEventListener('direct-rules-changed',load);};
  }, []);
  const [editServer, setEditServer] = useState<Server | null>(null);

  const [linkFlash, setLinkFlash] = useState(false);
  const linkFlashTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => { if (linkFlashTimerRef.current) clearTimeout(linkFlashTimerRef.current); };
  }, []);

  useEffect(() => {
    return wdttLinkStore.subscribe((link) => {
      if (!link) return;
      const consumed = wdttLinkStore.consume();
      if (!consumed) return;

      const applyLink = async () => {
        const h4 = consumed.hashes.slice(0, 4);
        const padded: [string,string,string,string] = [h4[0]??'', h4[1]??'', h4[2]??'', h4[3]??''];

        // Генерируем уникальное имя: "Сервер 1", "Сервер 2", ...
        const existingNames = serverStore.getAll().map(s => s.name);
        let autoName = consumed.name || 'Сервер';
        if (autoName === 'Server') autoName = 'Сервер';
        let counter = 1;
        while (existingNames.includes(`${autoName} ${counter}`)) counter++;
        const name = `${autoName} ${counter}`;

        await CreateProfile(name, {
          peer: consumed.host,
          password: consumed.password,
          hashes: h4 as unknown as string[],
          workers: consumed.workers,
          turn: '', port: consumed.port || '', device_id: '', listen: '', turn_tcp: false,
        });
        const s = await serverStore.add({
          name,
          host: consumed.host,
          password: consumed.password,
          hashes: padded,
          power: consumed.workers,
        });
        setServers(serverStore.getAll());
        if (tunnelStore.get() === 'idle') setSelected({ ...s });
        setLinkFlash(true);
        if (linkFlashTimerRef.current) clearTimeout(linkFlashTimerRef.current);
        linkFlashTimerRef.current = setTimeout(() => setLinkFlash(false), 800);
        toastStore.show(`Профиль добавлен: ${name}`, 3000);
      };
      applyLink().catch(e => {
        console.warn('applyLink failed:', e);
        toastStore.show('Не удалось добавить сервер по ссылке', 3000);
      });
    });
  }, []);

  const doConnect = (cur: Server) => startTunnel(() => {
    if (cur.kind === 'xray') return ConnectXray(cur.link ?? '', cur.name);
    const hashes = (cur.hashes ?? []).filter(h => h.trim());
    const settings = settingsStore.get();
    return WailsConnect({
      peerAddr: cur.host, password: cur.password, hashes, deviceId: cur.deviceId,
      workers: cur.power || Math.max(9, hashes.length * 9),
      captchaMode: 'auto', obfsMode: settings.obfsMode || 'audio', turnTcp: settings.turnTcp || false,
    });
  });

  const handleTunnel = () => {
    if (tunnelStore.get() !== 'idle') void stopTunnel();
    else if (selectedRef.current) void doConnect(selectedRef.current);
  };

  const switchingRef = useRef(false);
  const handleSelect = async (server: Server) => {
    setListOpen(false);
    if (server.id === selectedRef.current?.id || switchingRef.current) return;
    const state = tunnelStore.get();
    if (state === 'unknown') {
      toastStore.show('Повторите отключение перед сменой сервера');
      return;
    }
    if (state === 'connecting' || state === 'disconnecting') {
      toastStore.show('Дождитесь завершения подключения или отключения');
      return;
    }
    if (state === 'idle') {
      selectedRef.current = server;
      setSelected({ ...server });
      return;
    }
    switchingRef.current = true;
    try {
      if (!await stopTunnel()) return;
      const target = serverStore.getAll().find(s => s.id === server.id);
      if (!target) {
        toastStore.show('Сервер уже удалён из списка');
        return;
      }
      selectedRef.current = target;
      serverStore.setLastSelectedId(target.id);
      setSelected(target);
      await doConnect(target);
    } finally {
      switchingRef.current = false;
    }
  };

  const handleAdd = async (data: Omit<Server, 'id'>) => {
    const s = await serverStore.add(data);
    setServers(serverStore.getAll());
    if (tunnelStore.get() === 'idle') {
      setSelected(s);
    }
    else toastStore.show('Сервер добавлен в список');
  };

  // Подписку добавляем целиком; повторная загрузка той же ссылки заменяет её серверы
  // (иконки и выбранный сервер сохраняются по имени)
  const applySubscription = async (sub: backend.Subscription, silent = false, refreshOnly = false) => {
    if (tunnelStore.get() !== 'idle' && selectedRef.current?.subUrl === sub.url) {
      throw new Error('Перед обновлением подписки отключитесь от её сервера');
    }
    const fresh = await serverStore.replaceSubscription(sub, refreshOnly);
    setServers(serverStore.getAll());
    const cur = selectedRef.current;
    if (!silent) {
      if (tunnelStore.get() === 'idle') setSelected(fresh.find(a => a.id === cur?.id) ?? fresh[0] ?? cur);
      toastStore.show(`«${sub.title}»: ${serversCount(fresh.length)}${sub.skipped ? `, пропущено ${sub.skipped} (протокол пока не поддерживается)` : ''}`, 4000);
    } else if (tunnelStore.get() === 'idle' && cur?.subUrl === sub.url) {
      setSelected(fresh.find(a => a.id === cur.id) ?? fresh[0]);
    }
  };
  const handleAddSubscription = (sub: backend.Subscription) => applySubscription(sub);

  const [pings, setPings] = useState<Record<string, number>>({});
  const [pinging, setPinging] = useState(false);
  const pingedAtRef = useRef(0);
  const pingGeneration=useRef(0);
  const pingAll = async () => {
    const links = serverStore.getAll().filter(s => s.kind === 'xray' && s.link).map(s => s.link!);
    if (links.length === 0) return;
    const revision=++pingGeneration.current;
    setPinging(true);
    setPings({});
    try {
      const results=await PingServers(links);if(revision!==pingGeneration.current)return;setPings(results ?? {});
      pingedAtRef.current = Date.now();
    } catch { /* без пинга список всё равно работает */ } finally {
      if(revision===pingGeneration.current)setPinging(false);
    }
  };

  const [busySub, setBusySub] = useState<string | null>(null);
  const refreshSub = async (url: string, silent = false) => {
    setBusySub(url);
    try {
      await applySubscription(await FetchSubscription(url), silent, true);
    } catch (e) {
      if (!silent) toastStore.show(`Подписка не обновилась: ${String(e)}`, 5000);
    } finally {
      setBusySub(null);
    }
  };

  // Подписки обновляются сами раз в сутки — при открытии приложения и списка
  const SUB_TTL = 24 * 60 * 60 * 1000;
  const refreshStaleSubs = async () => {
    const stale = new Set(serverStore.getAll().filter(s => s.subUrl && Date.now() - (s.subUpdated ?? 0) > SUB_TTL).map(s => s.subUrl!));
    for (const url of stale) await refreshSub(url, true);
  };
  // queueMicrotask: состояние меняется уже после эффекта, а не синхронно внутри него
  useEffect(() => {
    let live = true;
    queueMicrotask(() => { if (live) void refreshStaleSubs(); });
    return () => { live = false; };
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const cancelPings=() => {++pingGeneration.current;void CancelPings();setPinging(false);};
  // Пинг — при открытии списка, если прошлый старше двух минут
  useEffect(() => {
    if (!listOpen) return;
    queueMicrotask(() => {
      refreshStaleSubs();
      if (Date.now() - pingedAtRef.current > 2 * 60 * 1000) pingAll();
    });
    return cancelPings;
  }, [listOpen]); // eslint-disable-line react-hooks/exhaustive-deps

  const handleRefreshSub = async (url: string) => {
    await refreshSub(url);
    pingAll();
  };

  const syncCatalog = () => {
    const all = serverStore.getAll();
    setServers(all);
    setSelected(prev => all.find(s => s.id === prev?.id) ?? all[0] ?? null);
  };

  const removeWithUndo = async (target: { subUrl: string } | { id: string }, message: string) => {
    try {
      const undo = await serverStore.removeWithUndo(target);
      syncCatalog();
      toastStore.show(message, 6000, {
        label: 'Вернуть',
        run: async () => {
          try {
            await undo();
            syncCatalog();
          } catch (e) {
            toastStore.show(`Не удалось восстановить: ${String(e)}`, 5000);
          }
        },
      });
    } catch (e) {
      toastStore.show(`Не удалось удалить: ${String(e)}`, 5000);
    }
  };

  const handleDeleteSub = (g: ServerGroup) => {
    if (!g.url) return;
    if (tunnelStore.get() !== 'idle' && selectedRef.current?.subUrl === g.url) {
      toastStore.show('Сначала отключитесь от сервера этой подписки', 4000);
      return;
    }
    return removeWithUndo({ subUrl: g.url }, `Подписка «${g.title}» удалена`);
  };

  const handleRemoveXray = (server: Server) => {
    if (tunnelStore.get() !== 'idle' && selectedRef.current?.id === server.id) {
      toastStore.show('Сначала отключитесь от этого сервера');
      return;
    }
    return removeWithUndo({ id: server.id }, `Удалён: ${server.name}`);
  };

  const handleSave = async (server: Server) => {
    await serverStore.update(server);
    const all = serverStore.getAll();
    setServers(all);
    if (selected?.id === server.id) setSelected(server);
  };

  const handleDelete = async (id: string) => {
    await serverStore.remove(id);
    const all = serverStore.getAll();
    setServers(all);
    if (selected?.id === id) setSelected(all[0] ?? null);
  };

  const [iconMenu, setIconMenu] = useState<{ server: Server; x: number; y: number } | null>(null);

  useEffect(() => {
    if (!listOpen && !iconMenu) return;
    const dismiss = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || document.querySelector('dialog[open]')) return;
      if (iconMenu) setIconMenu(null);
      else setListOpen(false);
    };
    const outside = (event: PointerEvent) => {
      if (!iconMenu && event.target instanceof Element && !event.target.closest('.status-bar, dialog')) setListOpen(false);
    };
    document.addEventListener('keydown', dismiss);
    document.addEventListener('pointerdown', outside);
    return () => {
      document.removeEventListener('keydown', dismiss);
      document.removeEventListener('pointerdown', outside);
    };
  }, [listOpen, iconMenu]);

  const handleIconClick = (e: React.MouseEvent, server: Server) => {
    e.stopPropagation();
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const height = Math.ceil(SERVER_ICONS.length / 6) * 40 + 14;
    const above = rect.top - height - 8;
    const below = Math.min(rect.bottom + 8, window.innerHeight - height - 12);
    setIconMenu({ server, x: rect.left, y: above >= 12 ? above : Math.max(12, below) });
  };

  const handlePickIcon = async (key: string) => {
    if (!iconMenu) return;
    const updated = { ...iconMenu.server, icon: key };
    await serverStore.update(updated);
    const all = serverStore.getAll();
    setServers(all);
    if (selected?.id === iconMenu.server.id) setSelected(updated);
    setIconMenu(null);
  };

  return (
    <>
      <main className={selected ? 'main' : 'main main--empty'}>
        <button type="button" className="btn-add" onClick={openAdd} aria-label="Добавить сервер">
          <IconPlus stroke={2} size={22} />
        </button>

        <div className="hero">
          <PowerButton
            tunnelState={tunnelState}
            linkFlash={linkFlash}
            selected={selected}
            onTunnel={handleTunnel}
          />
          <div role="status" className={`status-chip status-chip--${chipState}`}>
            <span className={`status-dot status-dot--${chipState}`} />
            {!selected && tunnelState === 'idle' ? 'Нет серверов' : title}
          </div>
          <AnimatePresence mode="wait" initial={false}>
            <motion.div
              key={selected?.id ?? 'none'}
              className="hero-title"
              title={selected?.name}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -6 }}
              transition={{ duration: 0.18 }}
            >
              {selected ? selected.name : 'UWDT'}
            </motion.div>
          </AnimatePresence>
          <div className="hero-sub">
            {!selected ? <button className="empty-server-action" onClick={openAdd}>Добавить сервер или подписку</button>
              : dnsWarning ? 'Проверьте исключения и DNS активной сети. Запросы могут идти напрямую.'
              : recoveryFailed ? 'Откройте «Исключения из туннеля» и проверьте маршрут нужного адреса'
              : tunnelState === 'unknown' ? 'Нажмите кнопку ещё раз, чтобы повторить отключение'
              : tunnelState === 'idle' ? 'Нажмите кнопку подключения'
              : health && tunnelState === 'connected' ? <span className="hero-stage">{health}</span>
              : degraded && tunnelState === 'connected' && selected.kind !== 'xray' ? <span className="hero-stage">Нет связи с серверами ВК · маршрут не подтверждён</span>
              : tunnelState === 'connecting' && stage ? <span key={stage} className="hero-stage">{stage}</span>
              : tunnelState === 'connected' && !recentTraffic ? 'Пока нет свежих данных о входящем трафике'
              : selected.kind === 'xray' ? (selected.group || 'VLESS') : 'VK TURN · звонки ВК'}
          </div>
          <button type="button" className="direct-summary" onClick={() => setRulesOpen(true)}>
            {summary}{ruleLabel && ` · ${ruleLabel}`}
          </button>
          <div hidden={!selected} aria-hidden={tunnelState !== 'connected'} className={`hero-stats${tunnelState === 'connected' ? ' hero-stats--on' : ''}`}>
            <StatsCard stats={stats} active={tunnelState === 'connected'} transport={selected?.kind === 'xray' ? selected.transport : undefined} />
          </div>
        </div>

        {servers.length > 0 && <ServerSelector
          servers={servers}
          selected={selected}
          listOpen={listOpen}
          onToggleList={() => setListOpen(o => !o)}
          onSelect={handleSelect}
          onIconClick={handleIconClick}
          onEdit={s => {
            if (tunnelStore.get() !== 'idle' && selectedRef.current?.id === s.id) {
              toastStore.show('Перед редактированием отключитесь от этого сервера');
              return;
            }
            setEditServer(s);
          }}
          onRemove={handleRemoveXray}
          pings={pings}
          pinging={pinging}
          busySub={busySub}
          onRefreshSub={handleRefreshSub}
          onDeleteSub={handleDeleteSub}
        />}

        {rulesOpen && <Excludes onClose={() => setRulesOpen(false)} />}
        {addServerOpen && <AddServer onClose={() => setAddServerOpen(false)} onAdd={handleAdd} onAddSubscription={handleAddSubscription} />}
        {editServer && (
          <EditServer
            server={editServer}
            onClose={() => setEditServer(null)}
            onSave={handleSave}
            onDelete={handleDelete}
          />
        )}

        {iconMenu && (
          <IconPicker
            iconMenu={iconMenu}
            onPick={handlePickIcon}
            onClose={() => setIconMenu(null)}
          />
        )}
      </main>

    </>
  );
}
