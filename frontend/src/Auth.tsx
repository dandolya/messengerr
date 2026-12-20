import { useState } from 'react'
import { api, errorText } from './api'

export function Auth({ done }: { done: () => void }) {
  const [register, setRegister] = useState(false),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  async function authenticate(path: string, body: unknown) {
    setBusy(true)
    setError('')
    try {
      await api(path, body)
      done()
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <main className="auth">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          authenticate(
            register ? 'register' : 'login',
            Object.fromEntries(new FormData(e.currentTarget)),
          )
        }}
      >
        <div className="brand">
          Messenge<span>RR</span>
        </div>
        <h1>{register ? 'Регистрация' : 'Вход'}</h1>
        <label>
          Логин
          <input
            required
            name="name"
            autoComplete="username"
            placeholder="Например, alex"
            maxLength={24}
          />
        </label>
        <label>
          Пароль
          <input
            required
            name="password"
            type="password"
            autoComplete={register ? 'new-password' : 'current-password'}
            placeholder="От 8 символов"
            minLength={8}
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <button disabled={busy} className="primary">
          {register ? 'Создать аккаунт' : 'Войти'}
        </button>
        <button
          type="button"
          className="link"
          onClick={() => {
            setRegister(!register)
            setError('')
          }}
        >
          {register ? 'Уже есть аккаунт? Войти' : 'Зарегистрироваться'}
        </button>
      </form>
    </main>
  )
}
