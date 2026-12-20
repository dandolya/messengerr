import { useState } from 'react'
import { api, errorText, time, type Chat, type Message } from './api'
import { Modal } from './modal'

function Content({ body, me }: { body: string; me: string }) {
  return (
    <>
      {body.split(/(@[a-zA-Z0-9_]{3,24}\b)/g).map((part, i) =>
        i % 2 ? (
          <mark
            key={i}
            className={part.toLowerCase() === '@' + me ? 'direct' : ''}
          >
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </>
  )
}

function readers(m: Message, c: Chat) {
  return Object.keys(c.Readers).filter(
    (name) => name !== m.Author && c.Readers[name] >= m.ID,
  )
}
export function Bubble({
  m,
  chat,
  me,
  open,
}: {
  m: Message
  chat: Chat
  me: string
  open: () => void
}) {
  const seen = readers(m, chat)
  const file = '/api/chats/' + chat.ID + '/messages/' + m.ID + '/file'
  const status = seen.length
    ? 'Прочитали ' + seen.join(', ')
    : 'Доставлено на сервер'
  const reactions = new Map<string, string[]>()
  for (const [name, emoji] of Object.entries(m.Votes ?? {})) {
    const names = reactions.get(emoji) ?? []
    names.push(name)
    reactions.set(emoji, names)
  }
  return (
    <article
      className={m.Author === me ? 'mine' : ''}
      onContextMenu={(e) => {
        if (!m.Deleted) {
          e.preventDefault()
          open()
        }
      }}
    >
      {chat.Group && m.Author !== me && <strong>{m.Author}</strong>}
      {m.Deleted ? (
        <i className="muted">Сообщение удалено</i>
      ) : (
        <>
          {m.Quote && (
            <blockquote>
              <strong>{m.Quote.Author}</strong>
              {m.Quote.Body}
            </blockquote>
          )}
          {m.Filename && (
            <div className="attachment">
              {m.Media.startsWith('image/') && (
                <a href={file} target="_blank" rel="noreferrer">
                  <img src={file} alt={m.Filename} />
                </a>
              )}
              <a href={file + '?download'} download={m.Filename}>
                ↓ {m.Filename}
              </a>
            </div>
          )}
          <Content body={m.Body} me={me} />
          {reactions.size > 0 && (
            <div className="votes">
              {Array.from(reactions, ([emoji, names]) => {
                return (
                  <button
                    key={emoji}
                    title={names.join(', ')}
                    className={names.includes(me) ? 'chosen' : ''}
                    onClick={open}
                  >
                    {emoji} {names.length}
                  </button>
                )
              })}
            </div>
          )}
        </>
      )}
      <small>
        {m.Edited && !m.Deleted && 'изм. '}
        {time(m.Sent)}
        {m.Author === me && !m.Deleted && (
          <span className="receipt" title={status} aria-label={status}>
            {seen.length ? '✓✓' : '✓'}
          </span>
        )}
        {!m.Deleted && (
          <button
            className="dots"
            aria-label="Действия с сообщением"
            onClick={open}
          >
            •••
          </button>
        )}
      </small>
    </article>
  )
}

type Actions = {
  m: Message
  chat: Chat
  me: string
  close: () => void
  reply: () => void
  edit: () => void
  update: (m: Message) => void
}
export function MessageActions({
  m,
  chat,
  me,
  close,
  reply,
  edit,
  update,
}: Actions) {
  const [confirm, ask] = useState(false),
    [error, fail] = useState(''),
    [busy, wait] = useState(false)
  const seen = readers(m, chat)
  async function act(emoji?: string) {
    wait(true)
    try {
      const path = 'chats/' + m.Chat + '/messages/' + m.ID
      const changed = emoji
        ? await api<Message>(
            path + '/reaction',
            { emoji: m.Votes?.[me] === emoji ? '' : emoji },
            'PUT',
          )
        : await api<Message>(path, undefined, 'DELETE')
      update(changed)
      close()
    } catch (e) {
      fail(errorText(e))
    } finally {
      wait(false)
    }
  }
  return (
    <Modal title={confirm ? 'Удалить для всех?' : 'Сообщение'} close={close}>
      <blockquote className="truncate">{m.Body || m.Filename}</blockquote>
      {confirm ? (
        <div className="row">
          <button onClick={close}>Отмена</button>
          <button className="danger" disabled={busy} onClick={() => act()}>
            Удалить
          </button>
        </div>
      ) : (
        <>
          <div className="emoji">
            {['👍', '❤️', '😂', '🔥', '😮', '😢'].map((e) => (
              <button
                key={e}
                disabled={busy}
                onClick={() => act(e)}
                className={m.Votes?.[me] === e ? 'chosen' : ''}
              >
                {e}
              </button>
            ))}
          </div>
          <div className="menu">
            <button onClick={reply}>Ответить</button>
            {m.Author === me && (
              <>
                <button onClick={edit}>Редактировать</button>
                <button className="danger" onClick={() => ask(true)}>
                  Удалить
                </button>
              </>
            )}
          </div>
          {Object.entries(m.Votes || {}).map(([name, v]) => (
            <div key={name}>
              {v} {name}
            </div>
          ))}
          {m.Author === me && (
            <small>
              {seen.length
                ? 'Прочитали ' + seen.join(', ')
                : 'Доставлено на сервер'}
            </small>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </Modal>
  )
}

export function ChatActions({
  chat,
  close,
  refresh,
}: {
  chat: Chat
  close: () => void
  refresh: () => void
}) {
  const [error, fail] = useState('')
  async function toggle() {
    try {
      await api('chats/' + chat.ID + '/mute', { muted: !chat.Muted }, 'PUT')
      refresh()
      close()
    } catch (e) {
      fail(errorText(e))
    }
  }
  return (
    <Modal title="Уведомления" close={close}>
      <p className="muted my-4">
        Уведомления появляются внутри приложения, когда открыт другой чат.
        Счётчик непрочитанных останется виден.
      </p>
      <button className="primary" onClick={toggle}>
        {chat.Muted ? 'Включить уведомления' : 'Отключить уведомления'}
      </button>
      {error && <p role="alert">{error}</p>}
    </Modal>
  )
}
