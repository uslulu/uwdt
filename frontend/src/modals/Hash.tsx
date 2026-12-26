import { useState } from 'react';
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
  const [creating, setCreating] = useState(false);
  const freeSlot = values.findIndex(v => !v.trim());
  const set = (i: number, v: string) => {
    const next = [...values] as [string, string, string, string];
    next[i] = v;
    setError('');
    setValues(next);
  };

  const create = async () => {
    if (freeSlot < 0 || creating) return;
    setCreating(true);
    setError('');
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
    if (values.some((v, i) => v.trim() && !normalized[i])) {
      setError('Укажите хеш VK или ссылку на звонок VK либо VK WorkSpace.');
      return;
    }
    const nonEmpty = normalized.filter(v => v !== '');
    if (new Set(nonEmpty).size !== nonEmpty.length) {
      setError('Каждый хеш можно указать только один раз.');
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
        <div className="sf-form">
          {error && <p role="alert" className="sf-error">{error}</p>}
          <p>Оставьте все поля пустыми, чтобы UWDT создавал новую ссылку VK WorkSpace при каждом подключении.</p>
          {values.map((v, i) => (
            <input key={['hash-a', 'hash-b', 'hash-c', 'hash-d'][i]} className="ui-input" placeholder={`Ссылка или хеш ${i + 1}`} disabled={creating} value={v} onChange={e => set(i, e.target.value)} />
          ))}
          <button type="button" className="ui-btn ui-btn--block" disabled={creating || freeSlot < 0} onClick={create}>
            {creating ? 'Создаём ссылку…' : 'Создать ссылку VK WorkSpace'}
          </button>
          <button type="button" className="ui-btn ui-btn--primary ui-btn--block" disabled={creating} onClick={save}>Сохранить</button>
        </div>
    </FormDialog>
  );
}
