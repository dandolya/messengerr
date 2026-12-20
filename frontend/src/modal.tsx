import { useEffect, useRef, type ReactNode } from 'react'
export function Modal({
  title,
  close,
  children,
}: {
  title: string
  close: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    ref.current?.showModal()
  }, [])
  return (
    <dialog ref={ref} onCancel={close} aria-label={title}>
      <header>
        <h2>{title}</h2>
        <button className="icon text-xl" aria-label="Закрыть" onClick={close}>
          ×
        </button>
      </header>
      {children}
    </dialog>
  )
}
