import { useEffect, useState, useRef, type FormEvent } from 'react'
import {
  api,
  errorText,
  time,
  day,
  type Chat,
  type Message,
  type Page,
  type Member,
} from './api'
import { Action, Icon, avatar } from './ui'
import { Members } from './groups'
import { Bubble, ChatActions, MessageActions } from './actions'

export function Thread({
  chat,
  me,
  refresh,
  back,
  version,
}: {
  chat: Chat
  me: string
  refresh: () => void
  back: () => void
  version: number
}) {
  const path = 'chats/' + chat.ID + '/messages'
  const [messages, setMessages] = useState<Message[]>([]),
    [more, setMore] = useState(false)
  const [query, setQuery] = useState(''),
    [show, setShow] = useState(false),
    [people, setPeople] = useState(false)
  const [text, setText] = useState(''),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [loading, setLoading] = useState(true)
  const box = useRef<HTMLDivElement>(null),
    generation = useRef(0)
  const [menu, setMenu] = useState(0),
    [settings, setSettings] = useState(false)
  const [reply, setReply] = useState<Message>(),
    [edit, setEdit] = useState<Message>(),
    [file, setFile] = useState<File>()
  const [names, setNames] = useState<Member[]>([])
  const input = useRef<HTMLTextAreaElement>(null),
    picker = useRef<HTMLInputElement>(null)
  const canSend = !busy && Boolean(text.trim() || file || edit?.Filename)
  const selected = messages.find((m) => m.ID === menu && !m.Deleted)
  const mention = text.match(/(?:^|\s)@(\w*)$/)?.[1]?.toLowerCase()
  useEffect(() => {
    let current = true
    api<Member[]>('chats/' + chat.ID + '/members')
      .then((v) => {
        if (current) setNames(v)
      })
      .catch((e) => setError(errorText(e)))
    return () => {
      current = false
    }
  }, [chat.ID, version])
  const latest = messages.at(-1)?.ID
  useEffect(() => {
    if (!latest || query || latest <= chat.Readers[me]) return
    const mark = () => {
      const el = box.current
      if (
        document.visibilityState === 'visible' &&
        el &&
        el.scrollHeight - el.scrollTop - el.clientHeight < 60
      )
        api('chats/' + chat.ID + '/read', { id: latest }, 'PUT').catch((e) =>
          setError(errorText(e)),
        )
    }
    const el = box.current
    const timer = setTimeout(mark, 300)
    el?.addEventListener('scrollend', mark)
    document.addEventListener('visibilitychange', mark)
    return () => {
      clearTimeout(timer)
      el?.removeEventListener('scrollend', mark)
      document.removeEventListener('visibilitychange', mark)
    }
  }, [latest, chat.Readers[me], query, me, chat.ID])
  function matches(m: Message) {
    const term = query.trim().toLowerCase()
    return (
      !term ||
      (!m.Deleted && (m.Body + ' ' + m.Filename).toLowerCase().includes(term))
    )
  }

  function update(m: Message) {
    if (m.Chat !== chat.ID) return
    const preview = m.Deleted
      ? 'Сообщение удалено'
      : (m.Body || m.Filename).slice(0, 120)
    setMessages((old) =>
      old
        .map((item) => {
          if (item.ID === m.ID) return m
          if (item.Quote?.ID !== m.ID) return item
          return { ...item, Quote: { ...item.Quote, Body: preview } }
        })
        .filter(matches),
    )
    setReply((old) => (old?.ID === m.ID ? (m.Deleted ? undefined : m) : old))
  }

  function clearMode() {
    if (edit) setText('')
    setEdit(undefined)
    setReply(undefined)
  }
  const url = path + '?q=' + encodeURIComponent(query.trim())
  function append(m: Message) {
    if (m.Chat !== chat.ID || !matches(m)) return
    const el = box.current
    if (!el) return
    const follow =
      m.Author === me || el.scrollHeight - el.scrollTop - el.clientHeight < 100
    setMessages((old) =>
      old.some((x) => x.ID === m.ID)
        ? old
        : [...old, m].sort((a, b) => a.ID - b.ID),
    )
    if (follow) requestAnimationFrame(() => (el.scrollTop = el.scrollHeight))
  }
  useEffect(() => {
    const id = ++generation.current
    setLoading(true)
    setMessages([])
    setMore(false)
    setError('')
    const timer = setTimeout(
      async () => {
        try {
          const page = await api<Page>(url)
          if (id !== generation.current) return
          // A WebSocket message may arrive before the first history request finishes.
          setMessages((live) => {
            const byID = new Map(
              page.messages.map((message) => [message.ID, message]),
            )
            for (const message of live) byID.set(message.ID, message)
            return Array.from(byID.values()).sort((a, b) => a.ID - b.ID)
          })
          setMore(page.more)
          requestAnimationFrame(() => {
            if (box.current) box.current.scrollTop = box.current.scrollHeight
          })
        } catch (e) {
          if (id === generation.current) setError(errorText(e))
        } finally {
          if (id === generation.current) setLoading(false)
        }
      },
      query ? 200 : 0,
    )
    function receive(e: Event) {
      append((e as CustomEvent<Message>).detail)
    }
    function changed(e: Event) {
      update((e as CustomEvent<Message>).detail)
    }
    window.addEventListener('message:update', changed)
    window.addEventListener('message:new', receive)
    return () => {
      clearTimeout(timer)
      generation.current++
      window.removeEventListener('message:update', changed)
      window.removeEventListener('message:new', receive)
    }
  }, [url, version])
  async function older() {
    const el = box.current
    if (!el || loading || !messages.length) return
    const id = generation.current
    setLoading(true)
    try {
      const page = await api<Page>(url + '&before=' + messages[0].ID)
      if (id !== generation.current) return
      const h = el.scrollHeight
      const previous = page.messages.reverse()
      setMessages((old) => [...previous, ...old])
      setMore(page.more)
      requestAnimationFrame(() => (el.scrollTop += el.scrollHeight - h))
    } catch (e) {
      if (id === generation.current) setError(errorText(e))
    } finally {
      if (id === generation.current) setLoading(false)
    }
  }
  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!canSend) return
    setBusy(true)
    setError('')
    const id = generation.current
    try {
      let body: unknown = { body: text, reply: reply?.ID }
      if (file) {
        const form = new FormData()
        form.set('body', text)
        form.set('file', file)
        if (reply) form.set('reply', String(reply.ID))
        body = form
      }
      const m = edit
        ? await api<Message>(path + '/' + edit.ID, body, 'PATCH')
        : await api<Message>(path, body)
      setFile(undefined)
      setReply(undefined)
      setEdit(undefined)
      setText((old) => (old === text ? '' : old))
      if (id === generation.current && box.current) edit ? update(m) : append(m)
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  function flip() {
    setShow(!show)
    setQuery('')
  }
  return (
    <section>
      <header>
        <span className="back">
          <Action name="back" label="К чатам" run={back} />
        </span>
        {avatar(chat.Title)}
        <div className="min-w-0 flex-1">
          <h2 className="truncate">{chat.Title}</h2>
          <small>
            {chat.Muted
              ? 'Без уведомлений'
              : chat.Group
                ? 'Группа'
                : 'Личный чат'}
          </small>
        </div>
        <Action
          name={show ? 'close' : 'search'}
          label={show ? 'Закрыть поиск' : 'Поиск по сообщениям'}
          run={flip}
        />
        {chat.Group && (
          <Action name="people" label="Участники" run={() => setPeople(true)} />
        )}
        <Action name="more" label="Уведомления" run={() => setSettings(true)} />
      </header>
      {show && (
        <div className="px-5 py-3">
          <input
            autoFocus
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Найти сообщение"
          />
        </div>
      )}
      <div className="history" ref={box}>
        {more && (
          <button
            className="link mx-auto block"
            disabled={loading}
            onClick={older}
          >
            Загрузить ещё
          </button>
        )}
        {!messages.length && (
          <p className="empty">
            {loading
              ? 'Загрузка…'
              : query
                ? 'Ничего не найдено'
                : 'Начните переписку'}
          </p>
        )}
        {messages.map((m, i) => (
          <div key={m.ID}>
            {(!i || day(messages[i - 1].Sent) !== day(m.Sent)) && (
              <div className="date">{day(m.Sent)}</div>
            )}
            {m.System ? (
              <div className="membership">
                <span title={time(m.Sent)}>{m.Body}</span>
              </div>
            ) : (
              <Bubble m={m} chat={chat} me={me} open={() => setMenu(m.ID)} />
            )}
          </div>
        ))}
      </div>
      {error && (
        <p role="alert" className="px-5">
          {error}
        </p>
      )}
      {selected && (
        <MessageActions
          m={selected}
          me={me}
          chat={chat}
          update={update}
          close={() => setMenu(0)}
          reply={() => {
            clearMode()
            setReply(selected)
            setMenu(0)
            requestAnimationFrame(() => input.current?.focus())
          }}
          edit={() => {
            setReply(undefined)
            setFile(undefined)
            setEdit(selected)
            setText(selected.Body)
            setMenu(0)
            requestAnimationFrame(() => input.current?.focus())
          }}
        />
      )}
      {settings && (
        <ChatActions
          chat={chat}
          close={() => setSettings(false)}
          refresh={refresh}
        />
      )}
      {(edit || reply) && (
        <div className="context row">
          <div className="flex-1 truncate">
            <b>{edit ? 'Редактирование' : 'Ответ ' + reply?.Author}</b>{' '}
            {edit?.Body || reply?.Body || reply?.Filename || edit?.Filename}
          </div>
          <Action name="close" label="Отменить" run={clearMode} />
        </div>
      )}
      {file && (
        <div className="context row">
          <span className="truncate">{file.name}</span>
          <Action
            name="close"
            label="Убрать файл"
            run={() => setFile(undefined)}
          />
        </div>
      )}
      {mention !== undefined && (
        <div className="context">
          {names
            .filter((x) => x.Name !== me && x.Name.startsWith(mention))
            .slice(0, 5)
            .map((x) => (
              <button
                key={x.Name}
                onClick={() => {
                  setText(text.replace(/@\w*$/, '@' + x.Name + ' '))
                  input.current?.focus()
                }}
              >
                @{x.Name}
              </button>
            ))}
        </div>
      )}
      <form className="composer row" onSubmit={submit}>
        {!edit && (
          <>
            <input
              type="file"
              hidden
              ref={picker}
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f && f.size <= 10 * 1024 * 1024 && f.size > 0) {
                  setFile(f)
                  setError('')
                } else if (f) setError('Выберите непустой файл до 10 МБ')
                e.target.value = ''
              }}
            />
            <Action
              name="clip"
              label="Прикрепить файл"
              run={() => picker.current?.click()}
            />
          </>
        )}
        <textarea
          ref={input}
          placeholder="Сообщение"
          rows={1}
          maxLength={4000}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (
              e.key === 'Enter' &&
              !e.shiftKey &&
              !e.nativeEvent.isComposing
            ) {
              e.preventDefault()
              e.currentTarget.form?.requestSubmit()
            }
          }}
        />
        <button
          className="primary icon"
          aria-label="Отправить"
          disabled={!canSend}
        >
          <Icon name="send" />
        </button>
      </form>
      {people && (
        <Members
          chat={chat}
          list={names}
          me={me}
          close={() => setPeople(false)}
          refresh={refresh}
        />
      )}
    </section>
  )
}
