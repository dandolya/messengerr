import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, errorText, time, day, type Account } from './api'
import { Action, avatar } from './ui'
import { Auth } from './Auth'
import { CreateChat } from './groups'
import { Thread } from './Thread'
import './style.css'

function App() {
  const [account, setAccount] = useState<Account | null>(),
    [id, setId] = useState(0),
    [filter, setFilter] = useState('')
  const [create, setCreate] = useState(false),
    [online, setOnline] = useState(false),
    [version, setVersion] = useState(0)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState<{
    Chat: number
    Author: string
    Body: string
    Filename?: string
    group?: boolean
  }>()
  const current = useRef({ account, id })
  current.current = { account, id }
  useEffect(() => {
    if (!notice) return
    const t = setTimeout(() => setNotice(undefined), 4500)
    return () => clearTimeout(t)
  }, [notice])
  const seq = useRef(0)
  async function refresh() {
    const n = ++seq.current
    try {
      const next = await api<Account>('chats')
      if (n === seq.current) {
        setAccount(next)
        setId((old) => (next.chats.some((chat) => chat.ID === old) ? old : 0))
        setError('')
      }
    } catch (e) {
      if (n === seq.current) setError(errorText(e))
    }
  }
  function reset() {
    seq.current++
    setNotice(undefined)
    setOnline(false)
    setAccount(null)
    setId(0)
    setFilter('')
    setCreate(false)
    setError('')
  }
  useEffect(() => {
    window.addEventListener('expired', reset)
    refresh()
    return () => window.removeEventListener('expired', reset)
  }, [])
  useEffect(() => {
    if (!account) return
    let ws: WebSocket,
      timer: number,
      stop = false
    function connect() {
      ws = new WebSocket(
        (location.protocol === 'https:' ? 'wss://' : 'ws://') +
          location.host +
          '/api/live',
      )
      ws.onmessage = (e) => {
        if (stop) return
        const v = JSON.parse(e.data)
        if (v.ready || v.refresh) {
          if (v.body) {
            const state = current.current
            const me = state.account?.name
            const group = state.account?.chats.find((c) => c.ID === v.refresh)
            if (
              me &&
              v.actor !== me &&
              !group?.Muted &&
              state.id !== v.refresh
            ) {
              setNotice({
                Chat: v.refresh,
                Author: v.actor,
                Body: v.added?.includes(me)
                  ? '@' + v.actor + ' добавил вас в группу'
                  : v.body,
                group: true,
              })
            }
          }
          setOnline(true)
          if (v.ready || current.current.id === v.refresh)
            setVersion((x) => x + 1)
        } else {
          if (v.update)
            window.dispatchEvent(
              new CustomEvent('message:update', { detail: v.update }),
            )
          else if (v.ID) {
            const state = current.current
            const target = state.account?.chats.find((c) => c.ID === v.Chat)
            if (
              target &&
              !target.Muted &&
              v.Author !== state.account?.name &&
              v.Chat !== state.id
            )
              setNotice(v)
            window.dispatchEvent(new CustomEvent('message:new', { detail: v }))
          }
        }
        refresh()
      }
      ws.onclose = () => {
        if (!stop) {
          setOnline(false)
          timer = window.setTimeout(() => {
            refresh()
            connect()
          }, 2500)
        }
      }
    }
    connect()
    return () => {
      stop = true
      clearTimeout(timer)
      ws.close()
    }
  }, [account?.name])
  if (account === null) return <Auth done={refresh} />
  if (!account)
    return (
      <div className="empty">
        {error ? (
          <button onClick={refresh}>{error} · Повторить</button>
        ) : (
          'Загрузка…'
        )}
      </div>
    )
  const active = account.chats.find((c) => c.ID === id)
  const chats = account.chats.filter((c) =>
    c.Title.toLowerCase().includes(filter.toLowerCase()),
  )
  return (
    <main className={active ? 'opened' : ''}>
      <aside>
        <header>
          <h1 className="flex-1">Чаты</h1>
          <Action name="plus" label="Новый чат" run={() => setCreate(true)} />
        </header>
        <div className="px-4 pb-3">
          <input
            type="search"
            placeholder="Поиск чатов"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        <nav>
          {chats.map((c) => (
            <button
              key={c.ID}
              className={'row ' + (c.ID === id ? 'selected' : '')}
              onClick={() => setId(c.ID)}
            >
              {avatar(c.Title)}
              <span className="flex-1 min-w-0">
                <span className="flex gap-2 items-center">
                  <b className="truncate flex-1">{c.Title}</b>
                  {c.Muted && <small>Тихо</small>}
                  {c.Unread > 0 && (
                    <span className={c.Muted ? 'badge silent' : 'badge'}>
                      {c.Unread}
                    </span>
                  )}
                  <small>
                    {c.Sent
                      ? day(c.Sent) === day(Date.now())
                        ? time(c.Sent)
                        : new Date(c.Sent).toLocaleDateString('ru', {
                            day: 'numeric',
                            month: 'numeric',
                          })
                      : ''}
                  </small>
                </span>
                <span className="block truncate muted">
                  {c.Preview || (c.Group ? 'Группа' : 'Личный чат')}
                </span>
              </span>
            </button>
          ))}
          {!chats.length && (
            <p className="empty">
              {filter ? (
                'Чаты не найдены'
              ) : (
                <button className="link" onClick={() => setCreate(true)}>
                  Начать переписку
                </button>
              )}
            </p>
          )}
        </nav>
        {error && <p role="alert">{error}</p>}
        <footer className="row">
          <b className="flex-1 truncate">@{account.name}</b>
          <Action
            name="logout"
            label="Выйти"
            run={async () => {
              try {
                await api('logout', {})
                reset()
              } catch (e) {
                setError(errorText(e))
              }
            }}
          />
        </footer>
      </aside>
      {notice &&
        notice.Chat !== id &&
        account.chats.some((c) => c.ID === notice.Chat) && (
          <button
            className="notice"
            aria-live="polite"
            onClick={() => {
              setId(notice.Chat)
              setNotice(undefined)
            }}
          >
            <b>
              {notice.group
                ? account.chats.find((c) => c.ID === notice.Chat)?.Title
                : notice.Author}
            </b>
            <span className="truncate block">
              {notice.Body || notice.Filename}
            </span>
          </button>
        )}
      {!online && <small className="fixed top-1 left-4">Подключение…</small>}
      {active ? (
        <Thread
          key={active.ID}
          refresh={refresh}
          chat={active}
          me={account.name}
          back={() => setId(0)}
          version={version}
        />
      ) : (
        <section>
          <div className="empty">
            Выберите чат или{' '}
            <button className="link" onClick={() => setCreate(true)}>
              создайте новый
            </button>
          </div>
        </section>
      )}
      {create && (
        <CreateChat
          close={() => setCreate(false)}
          open={async (id) => {
            setCreate(false)
            setFilter('')
            await refresh()
            setId(id)
          }}
        />
      )}
    </main>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
