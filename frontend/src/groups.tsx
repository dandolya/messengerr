import { useState, type FormEvent } from 'react'
import { api, errorText, type Chat, type Member } from './api'
import { Modal } from './modal'
import { avatar } from './ui'

export function CreateChat({
  close,
  open,
}: {
  close: () => void
  open: (id: number) => void
}) {
  const [group, setGroup] = useState(false),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    setBusy(true)
    try {
      open(
        await api<number>('chats', {
          group,
          title: data.get('title'),
          names: String(data.get('names'))
            .split(/[,\s]+/)
            .filter(Boolean),
        }),
      )
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title="Новый чат" close={close}>
      <div className="flex gap-2 my-4">
        {['Личный', 'Группа'].map((v, i) => (
          <button
            key={v}
            className={group === !!i ? 'selected' : ''}
            onClick={() => {
              setGroup(!!i)
              setError('')
            }}
          >
            {v}
          </button>
        ))}
      </div>
      <form onSubmit={submit}>
        {group && (
          <label>
            Название группы
            <input required name="title" maxLength={80} />
          </label>
        )}
        <label>
          {group ? 'Логины через запятую' : 'Логин собеседника'}
          <input
            name="names"
            required={!group}
            placeholder={group ? 'alex, anna' : 'alex'}
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <button disabled={busy} className="primary">
          {group ? 'Создать группу' : 'Открыть чат'}
        </button>
      </form>
    </Modal>
  )
}

type Decision =
  | { kind: 'transfer' | 'remove'; name: string }
  | { kind: 'leave' }

export function Members({
  chat,
  close,
  refresh,
  list,
  me,
}: {
  chat: Chat
  close: () => void
  refresh: () => void
  list: Member[]
  me: string
}) {
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [decision, confirm] = useState<Decision>()
  const path = 'chats/' + chat.ID
  const successor = list.find((m) => m.Name !== me)
  const leaving = decision?.kind === 'leave'
  const transferring = decision?.kind === 'transfer'

  async function change() {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      switch (decision?.kind) {
        case 'leave':
          await api(path + '/members/me', undefined, 'DELETE')
          break
        case 'transfer':
          await api(path + '/owner', { name: decision.name }, 'PUT')
          break
        case 'remove':
          await api(path + '/members', { name: decision.name }, 'DELETE')
          break
        default:
          await api(path + '/members', { name })
      }
      refresh()
      close()
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  if (decision) {
    const action = leaving
      ? 'Выйти из группы'
      : transferring
        ? 'Передать права'
        : 'Удалить участника'
    return (
      <Modal title={action + '?'} close={close}>
        <p className="my-4 break-words">
          {decision.kind === 'leave' ? (
            <>
              Вы потеряете доступ к группе «{chat.Title}».{' '}
              {chat.Admin &&
                (successor
                  ? 'Права администратора получит @' + successor.Name + '.'
                  : 'В группе больше нет участников.')}
            </>
          ) : decision.kind === 'transfer' ? (
            <>
              @{decision.name} станет администратором. Вы останетесь обычным
              участником.
            </>
          ) : (
            <>@{decision.name} потеряет доступ к переписке.</>
          )}
        </p>
        {error && <p role="alert">{error}</p>}
        <div className="row justify-end">
          <button
            disabled={busy}
            onClick={() => {
              confirm(undefined)
              setError('')
            }}
          >
            Отмена
          </button>
          <button
            className={transferring ? 'primary' : 'danger'}
            disabled={busy}
            onClick={change}
          >
            {transferring ? 'Передать' : leaving ? 'Выйти' : 'Удалить'}
          </button>
        </div>
      </Modal>
    )
  }
  return (
    <Modal title="Участники" close={close}>
      {chat.Admin && (
        <form
          className="row my-4"
          onSubmit={(e) => {
            e.preventDefault()
            change()
          }}
        >
          <input
            required
            placeholder="Логин"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <button className="primary" disabled={busy}>
            Добавить
          </button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {list.map((m) => (
        <div key={m.Name} className="row py-2">
          {avatar(m.Name)}
          <div className="flex-1 min-w-0">
            <b className="block truncate">{m.Name}</b>
            {chat.Admin && !m.Admin && (
              <div className="member-actions">
                <button
                  onClick={() => confirm({ kind: 'transfer', name: m.Name })}
                >
                  Передать права
                </button>
                <button
                  className="danger"
                  onClick={() => confirm({ kind: 'remove', name: m.Name })}
                >
                  Удалить
                </button>
              </div>
            )}
          </div>
          {m.Admin && <small>Админ</small>}
        </div>
      ))}
      <button
        className="danger mt-4 w-full"
        disabled={busy || !list.length}
        onClick={() => confirm({ kind: 'leave' })}
      >
        Выйти из группы
      </button>
    </Modal>
  )
}
