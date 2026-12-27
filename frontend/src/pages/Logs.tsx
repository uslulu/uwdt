import { useState, useEffect, useRef, useCallback } from 'react';
import { IconSearch, IconTrashX, IconCopy, IconCheck, IconDeviceFloppy, IconX, IconTerminal2 } from '@tabler/icons-react';
import { SaveLogs, GenerateReport } from '../../wailsjs/go/backend/App';
import { toastStore } from '../lib/stores/toastStore';
import { logStore, type LogEntry } from '../lib/stores/logStore';
import '../components/ui.css';
import './Logs.css';

type Filter = 'ALL' | 'INFO' | 'WARN' | 'ERROR' | 'DEBUG';

export default function Logs() {
  const [filter, setFilter] = useState<Filter>('ALL');
  const [search, setSearch] = useState('');
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const [copied, setCopied] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const autoScroll = useRef(true);

  useEffect(() => logStore.subscribe(setEntries), []);

  useEffect(() => {
    const list = listRef.current;
    if (autoScroll.current && list) list.scrollTop = list.scrollHeight;
  }, [entries]);

  const onScroll = useCallback(() => {
    const el = listRef.current;
    if (!el) return;
    autoScroll.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
  }, []);

  const visible = entries.filter(e => {
    if (filter !== 'ALL' && e.level !== filter) return false;
    if (search && !e.message.toLowerCase().includes(search.toLowerCase())) return false;
    return true;
  });

  const copiedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(await GenerateReport());
    } catch {
      toastStore.show('Не удалось скопировать сводку диагностики');
      return;
    }
    toastStore.show('Сводка диагностики скопирована без текста журнала');
    setCopied(true);
    if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current);
    copiedTimerRef.current = setTimeout(() => setCopied(false), 1500);
  };

  useEffect(() => {
    return () => { if (copiedTimerRef.current) clearTimeout(copiedTimerRef.current); };
  }, []);

  return (
    <>
      <main className="logs-main">
        <div className="logs-card">
          <div className="logs-toolbar">
            <div className="search-wrap">
              <div className="search-inner">
                <input
                  className="search-input"
                  ref={searchRef}
                  placeholder="Поиск по журналу"
                  aria-label="Поиск по журналу"
                  onKeyDown={event => { if (event.key === 'Escape') setSearch(''); }}
                  value={search}
                  onChange={e => setSearch(e.target.value)}
                />
                {search ? (
                  <button type="button" className="search-clear" aria-label="Очистить поиск"
                    onClick={() => { setSearch(''); searchRef.current?.focus(); }}>
                    <IconX size={16} />
                  </button>
                ) : <IconSearch size={18} className="search-icon" />}
              </div>
            </div>
            <div className="logs-toolbar-right">
              <div className="filter-group">
                {(['ALL', 'INFO', 'WARN', 'ERROR', 'DEBUG'] as Filter[]).map(f => (
                  <button type="button" key={f} aria-pressed={filter === f} className={`filter-btn${filter === f ? ' filter-btn--active' : ''}`} onClick={() => setFilter(f)}>{f === 'ALL' ? 'Все' : f}</button>
                ))}
              </div>
              <button type="button" className="icon-btn" onClick={() => {
                SaveLogs().then(p => { if (p) toastStore.show('Сводка диагностики сохранена в ' + p, 4000); }).catch(e => toastStore.show(String(e), 4000));
              }} title="Сохранить сводку диагностики без текста журнала" aria-label="Сохранить сводку диагностики">
                <IconDeviceFloppy stroke={2} size={16} />
              </button>
              <button type="button" className="icon-btn" disabled={!entries.length} onClick={logStore.clear} title="Очистить список на экране. Файл журнала сохранится" aria-label="Очистить список на экране">
                <IconTrashX stroke={2} size={16} />
              </button>
              <button type="button" className={`icon-btn${copied ? ' icon-btn--copied' : ''}`} onClick={handleCopy} title={copied ? 'Скопировано!' : 'Копировать сводку диагностики без текста журнала'} aria-label="Копировать сводку диагностики">
                {copied ? <IconCheck stroke={2} size={16} /> : <IconCopy stroke={2} size={16} />}
              </button>
            </div>
          </div>

          {visible.length === 0 ? (
            <div className="logs-empty">
              {entries.length === 0 ? <IconTerminal2 size={28} /> : <IconSearch size={28} />}
              <strong>{entries.length === 0 ? 'Журнал пуст' : 'Ничего не найдено'}</strong>
              {entries.length === 0 ? 'Здесь появятся сообщения о подключении' : (
                <button type="button" className="ui-btn ui-btn--secondary"
                  onClick={() => { setSearch(''); setFilter('ALL'); }}>Сбросить фильтры</button>
              )}
            </div>
          ) : (
            <div className="logs-list" ref={listRef} onScroll={onScroll}>
              {visible.map(e => (
                <div key={e.id} className="log-row">
                  <span className="log-time">{e.time}</span>
                  <span className={`log-level log-level--${e.level}`}>{e.level}</span>
                  <span className="log-msg">{e.message}</span>
                  {e.count > 1 && <span className="log-count">×{e.count}</span>}
                </div>
              ))}
            </div>
          )}
        </div>
      </main>
    </>
  );
}