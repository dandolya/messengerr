export const avatar = (name: string) => (
  <span className="avatar">{name[0]?.toUpperCase()}</span>
)
const paths = {
  clip: 'M20 11 11 20a6 6 0 0 1-8-8L13 2a4 4 0 0 1 6 6L9 18a2 2 0 0 1-3-3l9-9',
  more: 'M5 12h.2M12 12h.2M19 12h.2',
  plus: 'M12 5v14M5 12h14',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0M15 15l6 6',
  back: 'M20 12H4m7-7-7 7 7 7',
  close: 'M6 6l12 12M6 18 18 6',
  send: 'M12 19V5m-6 6 6-6 6 6',
  logout: 'M10 4H4v16h6M9 12h12m-5-5 5 5-5 5',
  people:
    'M15 20v-2a6 5 0 0 0-12 0v2M12.5 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0M16 4q6 3 0 6m1 4q4 1 4 6',
}
export function Icon({ name }: { name: keyof typeof paths }) {
  return (
    <svg
      aria-hidden
      width="20"
      height="20"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  )
}
export function Action({
  name,
  label,
  run,
}: {
  name: keyof typeof paths
  label: string
  run: () => void
}) {
  return (
    <button
      type="button"
      className="icon"
      title={label}
      aria-label={label}
      onClick={run}
    >
      <Icon name={name} />
    </button>
  )
}
