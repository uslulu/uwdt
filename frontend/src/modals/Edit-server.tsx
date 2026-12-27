import { useState } from 'react';
import type React from 'react';
import { IconCircleHalf2, IconHash, IconEye, IconEyeOff, IconX } from '@tabler/icons-react';
import type { Server } from '../lib/types';
import Hash from './Hash';
import { EditProfile, DeleteProfile } from '../../wailsjs/go/backend/App';
import FormDialog from '../components/FormDialog';
import '../components/ui.css';
import './server-form.css';

interface Props {
  server: Server;
  onClose: () => void;
  onSave: (server: Server) => void;
  onDelete: (id: string) => void;
}

export default function EditServer({ server, onClose, onSave, onDelete }: Props) {
  const [name, setName] = useState(server.name);
  const lastColon = server.host.lastIndexOf(':');
  const ip = lastColon !== -1 ? server.host.slice(0, lastColon) : server.host;
  const port0 = lastColon !== -1 ? server.host.slice(lastColon + 1) : '56000';
  const [serverIp, setServerIp] = useState(ip);
  const [serverPort, setServerPort] = useState(port0);
  const [password, setPassword] = useState(server.password);
  const [showPassword, setShowPassword] = useState(false);
  const [hashes, setHashes] = useState<[string,string,string,string]>(
    server.hashes ?? ['', '', '', '']
  );
  const [hashOpen, setHashOpen] = useState(false);

  const filledHashes = hashes.filter(h => h.trim()).length;
  const powerMax = Math.max(1, filledHashes) * 27;
  const [power, setPower] = useState<number>(server.power ?? Math.max(9, filledHashes * 9));

  const handleHashSave = (h: [string, string, string, string]) => {
    setHashes(h);
    const filled = h.filter(x => x.trim()).length;
    const newMax = Math.max(1, filled) * 27;
    setPower(p => Math.min(p, newMax) || Math.max(9, filled * 9));
  };

  const [confirmDelete, setConfirmDelete] = useState(false);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    if (!name.trim() || !serverIp.trim() || saving) return;
    setError('');
    setSaving(true);
    const updated: Server = {
      ...server,
      name: name.trim(),
      host: `${serverIp.trim()}:${serverPort.trim() || '56000'}`,
      password,
      hashes,
      power,
    };
    try {
      await EditProfile(server.name, updated.name, {
        peer: updated.host,
        password: updated.password,
        hashes,
        workers: power,
        turn: '', port: '', device_id: '', listen: '',
        turn_tcp: false,
      });
      await onSave(updated);
    } catch (e) {
      setError(String(e));
      setSaving(false);
      return;
    }

    setSaving(false);
    onClose();
  };

  const handleDelete = async () => {
    if (saving) return;
    setSaving(true);
    setError('');
    try {
      await DeleteProfile(server.name);
      await onDelete(server.id);
      onClose();
    } catch (e) {
      setError(String(e));
      setSaving(false);
      setConfirmDelete(false);
    }
  };

  const closeEditor = () => { if (!saving) onClose(); };

  return (
    <>
      <FormDialog title="Редактирование сервера" onClose={closeEditor}>
        <div className="ui-modal-head">
          <IconCircleHalf2 size={20} />
          <span className="ui-modal-title">Редактирование сервера</span>
          <button type="button" className="ui-icon-btn" disabled={saving} onClick={closeEditor} aria-label="Закрыть"><IconX size={18} /></button>
        </div>
        <form className="sf-form" onSubmit={event => { event.preventDefault(); void handleSave(); }}>
          <label className="sf-field">Название сервера
            <input disabled={saving} className="ui-input" value={name} onChange={e => setName(e.target.value)} />
          </label>
          <div className="sf-row">
            <label className="sf-field">Адрес сервера
              <input disabled={saving} className="ui-input" value={serverIp} onChange={e => setServerIp(e.target.value)} />
            </label>
            <label className="sf-field sf-port">Порт
              <input disabled={saving} className="ui-input" placeholder="56000" inputMode="numeric" value={serverPort} onChange={e => setServerPort(e.target.value)} />
            </label>
          </div>
          <div className="sf-field">
            <label htmlFor="edit-password">Пароль туннеля</label>
            <div className="sf-pw-wrap">
              <input id="edit-password" disabled={saving} className="ui-input" type={showPassword ? 'text' : 'password'} value={password} onChange={e => setPassword(e.target.value)} />
              <button type="button" className="sf-pw-toggle" onClick={() => setShowPassword(v => !v)} aria-label={showPassword ? 'Скрыть пароль' : 'Показать пароль'}>
                {showPassword ? <IconEyeOff size={18} /> : <IconEye size={18} />}
              </button>
            </div>
          </div>

          <div className="sf-slider-wrap">
            <div className="sf-slider-label">
              <span>Мощность (всего потоков)</span>
              <span>{power}</span>
            </div>
            <input
              type="range" disabled={saving} min={9} max={powerMax} step={9}
              value={Math.min(power, powerMax)}
              className="sf-slider"
              style={{ '--v': Math.round((Math.min(power, powerMax) - 9) / Math.max(powerMax - 9, 1) * 100) } as React.CSSProperties}
              onChange={e => setPower(+e.target.value)}
              aria-label="Мощность — всего потоков, шаг 9"
            />
          </div>

          <button
            type="button"
            className="sf-hash-btn" disabled={saving}
            onClick={() => setHashOpen(true)}
          >
            <IconHash stroke={2} size={16} />
            {filledHashes ? `Ссылки на звонки (${filledHashes}/4)` : 'Ссылка на звонок · автоматически'}
          </button>

          {error && <p role="alert" className="sf-error">{error}</p>}
          <div className="sf-actions">
            <button type="button" className="ui-btn sf-delete" disabled={saving} onClick={() => setConfirmDelete(true)}>Удалить…</button>
            <button type="submit" className="ui-btn ui-btn--primary" disabled={!name.trim() || !serverIp.trim() || saving}>
              {saving && !confirmDelete ? 'Сохранение…' : 'Сохранить'}
            </button>
          </div>
        </form>
      </FormDialog>
      {confirmDelete && (
        <FormDialog title="Удалить сервер?" onClose={() => { if (!saving) setConfirmDelete(false); }}>
          <div className="sf-form">
            <span className="ui-modal-title">Удалить сервер?</span>
            <p className="sf-description">Профиль «{server.name}» и его настройки будут удалены с этого устройства.</p>
            <div className="sf-actions">
              <button type="button" className="ui-btn ui-btn--secondary" disabled={saving} onClick={() => setConfirmDelete(false)}>Отмена</button>
              <button type="button" className="ui-btn ui-btn--danger" disabled={saving} onClick={handleDelete}>
                {saving ? 'Удаление…' : 'Удалить'}
              </button>
            </div>
          </div>
        </FormDialog>
      )}
      {hashOpen && (
        <Hash
          hashes={hashes}
          onClose={() => setHashOpen(false)}
          onSave={handleHashSave}
        />
      )}
    </>
  );
}
