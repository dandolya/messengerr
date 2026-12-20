export type Chat = {
  ID: number
  Title: string
  Group: boolean
  Admin: boolean
  Muted: boolean
  Unread: number
  Readers: Record<string, number>
  Preview: string
  Sent: number
}
export type Account = { name: string; chats: Chat[] }
export type Member = { Name: string; Admin: boolean }
export type Message = {
  System: boolean
  ID: number
  Chat: number
  Author: string
  Body: string
  Edited: boolean
  Deleted: boolean
  Filename: string
  Media: string
  Quote: Pick<Message, 'ID' | 'Author' | 'Body'> | null
  Votes: Record<string, string> | null
  Sent: number
}
export type Page = { messages: Message[]; more: boolean }

export async function api<T>(
  path: string,
  body?: unknown,
  method = body ? 'POST' : 'GET',
): Promise<T> {
  const res = await fetch('/api/' + path, {
    method,
    headers:
      body instanceof FormData ? {} : { 'Content-Type': 'application/json' },
    body: body instanceof FormData ? body : JSON.stringify(body),
  })
  if (res.status === 401 && path !== 'login')
    window.dispatchEvent(new Event('expired'))
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Ошибка запроса')
  return data
}
export const errorText = (e: unknown) =>
  e instanceof TypeError ? 'Нет связи с сервером' : (e as Error).message
export const time = (n: number) =>
  new Date(n).toLocaleTimeString('ru', { hour: '2-digit', minute: '2-digit' })
export const day = (n: number) =>
  new Date(n).toLocaleDateString('ru', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  })
