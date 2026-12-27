import { useRef, useState } from 'react';
import { IconHash, IconX } from '@tabler/icons-react';
import { CreateWorkspaceCall } from '../../wailsjs/go/backend/App';
import FormDialog from '../components/FormDialog';
import '../components/ui.css';
import './server-form.css';

const normalize = (v: string) => {
  v = v.trim();
  const workspace = /^https:\/\/calls\.myteam\.mail\.ru\/join\/([A-Za-z0-9_-]+)(?:[?#].*)?$/i.exec(v);
  if (workspace) return `https://calls.myteam.mail.ru/join/${workspace[1]}`;
  if (/^https?:\/\//i.test(v) && !/^https?:\/\/vk\.(?:com|ru)\/call\/join\//i.test(v)) return '';
  const idx = v.toLowerCase().indexOf('/call/join/');
  if (idx !== -1) v = v.slice(idx + '/call/join/'.length);
  return v.split(/[?#/]/)[0].trim();
};

interface Props {
  hashes: [string, string, string, string];
  onClose: () => void;
  onSave: (hashes: [string, string, string, string]) => void;
}

export default function Hash({ hashes, onClose, onSave }: Props) {
  const [values, setValues] = useState<[string, string, string, string]>([...hashes] as [string, string, string, string]);

  const [error, setError] = useState('');
  const inputs = useRef<(HTMLInputElement | null)[]>([]);
  const [invalid, setInvalid] = useState<number | null>(null);
  const [creating, setCreating] = useState(false);
  const freeSlot = values.findIndex(v => !v.trim());
  const set = (i: number, v: string) => {
    const next = [...values] as [string, string, string, string];
    next[i] = v;
    setError('');
    setInvalid(null);
    setValues(next);
  };

  const create = async () => {
    if (freeSlot < 0 || creating) return;
    setCreating(true);
    setError('');
    setInvalid(null);
    try {
      const link = await CreateWorkspaceCall();
      setValues(current => {
        const next: typeof values = [...current];
        next[freeSlot] = link;
        return next;
      });
    } catch (e) {
      setError(String(e));
    } finally {
      setCreating(false);
    }
  };

  const save = () => {
    const normalized = values.map(normalize) as [string, string, string, string];
    for (const [i, value] of normalized.entries()) {
      if (!values[i].trim()) continue;
      const first = normalized.indexOf(value);
      if (value && first === i) continue;
      setInvalid(i);
      setError(value
        ? `Ссылка в поле ${i + 1} повторяет поле ${first + 1}. Укажите другую или очистите поле.`
        : `Поле ${i + 1}: укажите хеш VK или ссылку на звонок VK либо VK WorkSpace.`);
      inputs.current[i]?.focus();
      return;
    }
    onSave(normalized);
    onClose();
  };

  return (
    <FormDialog title="Ссылки на звонки" onClose={onClose}>
        <div className="ui-modal-head">
          <IconHash stroke={2} size={20} />
          <span className="ui-modal-title">Ссылки на звонки</span>
          <button type="button" className="ui-icon-btn" onClick={onClose} aria-label="Закрыть"><IconX size={18} /></button>
        </div>
        <form className="sf-form" onSubmit={event => { event.preventDefault(); if (!creating) save(); }}>
          <p className="sf-description">Если все поля пустые, UWDT создаёт новую ссылку VK WorkSpace при каждом подключении.</p>
          {values.map((v, i) => (
            <label className="sf-link" key={i}>
              <span className="sf-link-number" aria-hidden="true">{i + 1}</span>
              <input ref={node => { inputs.current[i] = node; }}
                className={invalid === i ? 'ui-input ui-input--error' : 'ui-input'}
                aria-invalid={invalid === i} aria-describedby={invalid === i ? 'hash-error' : undefined}
                aria-label={`Ссылка или хеш ${i + 1}`} placeholder="Ссылка или хеш"
                disabled={creating} value={v} onChange={e => set(i, e.target.value)} />
            </label>
          ))}
          {error && <p id="hash-error" role="alert" className="sf-error">{error}</p>}
          <button type="button" className="ui-btn ui-btn--secondary ui-btn--block" disabled={creating || freeSlot < 0} onClick={create}>
            {creating ? 'Создаём ссылку…' : 'Создать ссылку VK WorkSpace'}
          </button>
          <button type="submit" className="ui-btn ui-btn--primary ui-btn--block" disabled={creating}>Сохранить</button>
        </form>
    </FormDialog>
  );
}
