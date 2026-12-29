export interface Config {
  server: string
  name?: string
  entity_prefix?: string
  entities?: Record<string, string>
  stale_after?: number
  graph?: boolean
}

export interface Entity {
  state: string
  attributes: Record<string, unknown>
  last_updated?: string
}
export interface Hass {
  states: Record<string, Entity | undefined>
  connected?: boolean
}

export interface Session {
  started: string
  state: string
  user?: string
  client?: string
  shares?: string[]
  share_connections: number
  incoming_rate?: number
  outgoing_rate?: number
  open_handles: number
  open_files?: number
  write_handles: number
  backup?: string
  last_activity?: string
}
export interface Handle {
  mode: string
  opened: string
  candidate_sessions?: string[] | null
  filename?: string
  backup?: string
}

// Entity IDs come from the discovery display names, not MQTT unique IDs.
const suffixes: Record<string, string> = {
  status: 'smb_status',
  sessions: 'session_details',
  open_files: 'open_paths',
  backup_started: 'backup_first_seen',
  previous_backup_started: 'previous_backup_first_seen',
}

export function entityId(config: Config, key: string) {
  const prefix = config.entity_prefix ?? 'samba_' + config.server.toLowerCase().replace(/-+/g, '_')
  return config.entities?.[key] ?? 'sensor.' + prefix + '_' + (suffixes[key] ?? key)
}

export function validate(config: Config) {
  const slug = /^[A-Za-z0-9_-]+$/
  if (!config || !config.server || !slug.test(config.server))
    throw new Error('Set server to the Samba monitor server ID.')
  if (config.entity_prefix !== undefined && !slug.test(config.entity_prefix))
    throw new Error('Use an entity prefix without the sensor domain.')
  if (
    config.stale_after !== undefined &&
    (!Number.isFinite(config.stale_after) || config.stale_after <= 0)
  )
    throw new Error('stale_after must be positive seconds.')
  if (config.graph !== undefined && typeof config.graph !== 'boolean')
    throw new Error('graph must be true or false.')
  for (const id of Object.values(config.entities ?? {})) {
    if (!/^sensor\.[a-z0-9_]+$/.test(id)) throw new Error('Use full sensor IDs in entities.')
  }
}

export const missing = '—'

export function readable(value?: string) {
  if (!value) return 'Unknown'
  return value[0].toUpperCase() + value.slice(1).replaceAll('_', ' ')
}

export function secondsSince(value: unknown, now: number) {
  return typeof value === 'string' ? Math.max(0, (now - Date.parse(value)) / 1000) : NaN
}

export function duration(seconds: number) {
  if (!Number.isFinite(seconds) || seconds < 0) return missing
  const minutes = Math.floor(seconds / 60)
  const hours = Math.floor(minutes / 60)
  if (hours >= 24) return Math.floor(hours / 24) + 'd ' + (hours % 24) + 'h'
  if (hours) return hours + 'h ' + (minutes % 60) + 'm'
  if (minutes) return minutes + 'm ' + Math.floor(seconds % 60) + 's'
  return Math.floor(seconds) + 's'
}

export function timestamp(value: unknown) {
  if (typeof value !== 'string' || !Number.isFinite(Date.parse(value))) return missing
  return new Date(value).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

export function rate(value: unknown, unit = 'B/s') {
  if (value === '' || (typeof value !== 'number' && typeof value !== 'string')) return missing
  let n = Number(value)
  if (!Number.isFinite(n) || n < 0) return missing
  const units = ['B/s', 'KiB/s', 'MiB/s', 'GiB/s', 'TiB/s']
  let i = 0
  if (unit === 'B/s') {
    while (n >= 1024 && i < units.length - 1) {
      n /= 1024
      i++
    }
    unit = units[i]
  }
  return n.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' ' + unit
}

export function groupHandles(input: unknown, sessions: Record<string, Session>) {
  const groups = new Map<string, Handle[]>()
  if (!Array.isArray(input)) return groups
  for (const handle of input) {
    if (!handle || typeof handle.mode !== 'string') continue
    const candidates = handle.candidate_sessions
    const key =
      Array.isArray(candidates) && candidates.length === 1 && Object.hasOwn(sessions, candidates[0])
        ? candidates[0]
        : ''
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(handle)
  }
  return groups
}
