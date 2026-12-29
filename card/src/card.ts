import { LitElement, html, nothing } from 'lit'
import { repeat } from 'lit/directives/repeat.js'
import { styles } from './styles'
import {
  duration,
  entityId,
  groupHandles,
  missing,
  rate,
  readable,
  secondsSince,
  timestamp,
  validate,
} from './model'
import type { Config, Handle, Hass, Session } from './model'

type Graph = HTMLElement & { setConfig(config: object): void; hass: Hass }
const countLabel = (n: number, noun: string) => n + ' ' + noun + (n === 1 ? '' : 's')
const icon = (name: string) => html`<ha-icon .icon=${'mdi:' + name}></ha-icon>`
const badge = (text: string, tone = '') => html`<span class="tag ${tone}">${text}</span>`

class SambaMonitorCard extends LitElement {
  static styles = styles
  static properties = { hass: { attribute: false }, config: { state: true }, now: { state: true } }
  declare hass: Hass
  declare config: Config
  declare now: number
  private timer?: number
  private graph?: Graph

  setConfig(config: Config) {
    validate(config)
    this.config = { ...config }
    this.graph = undefined
    if (config.graph) customElements.whenDefined('mini-graph-card').then(() => this.requestUpdate())
  }

  connectedCallback() {
    super.connectedCallback()
    this.now = Date.now()
    this.timer = window.setInterval(() => {
      this.now = Date.now()
    }, 5000)
  }

  disconnectedCallback() {
    window.clearInterval(this.timer)
    super.disconnectedCallback()
  }

  getGridOptions() {
    return { columns: 12, rows: 'auto' }
  }

  getCardSize() {
    return Math.ceil((this.offsetHeight || 410) / 50)
  }

  private entity(key: string) {
    return this.hass.states[entityId(this.config, key)]
  }

  private value(key: string) {
    const raw = this.entity(key)?.state
    return raw && !['unknown', 'unavailable', 'None'].includes(raw) ? raw : undefined
  }

  private age(value: unknown) {
    const elapsed = secondsSince(value, this.now)
    return Number.isFinite(elapsed) ? duration(elapsed) + ' ago' : missing
  }

  private history() {
    if (!this.config.graph) return nothing
    if (!customElements.get('mini-graph-card'))
      return html`<small>History requires mini-graph-card.</small>`
    if (!this.graph) {
      const graph = document.createElement('mini-graph-card') as Graph
      graph.setConfig({
        type: 'custom:mini-graph-card',
        hours_to_show: 6,
        points_per_hour: 30,
        height: 64,
        line_width: 2,
        y_axis: { primary: { lower_bound: 0 } },
        show: { name: false, icon: false, state: false, legend: false, points: false, fill: false },
        entities: [
          { entity: entityId(this.config, 'incoming_rate'), name: 'Incoming', color: '#0aa994' },
          { entity: entityId(this.config, 'outgoing_rate'), name: 'Outgoing', color: '#558beb' },
        ],
      })
      this.graph = graph
    }
    if (this.graph.hass !== this.hass) this.graph.hass = this.hass
    return html`<small class="range">Last 6 hours</small>${this.graph}`
  }

  private bandwidth(key: string, label: string, incoming: boolean) {
    const unit = this.entity(key)?.attributes.unit_of_measurement
    const text = rate(this.value(key), typeof unit === 'string' ? unit : undefined)
    return html`<div class="flow ${incoming ? 'in' : 'out'}">
      ${icon(incoming ? 'arrow-down' : 'arrow-up')}
      <div><small>${label}</small><strong>${text}</strong></div>
    </div>`
  }

  private metric(key: string, label: string) {
    const value = this.value(key)
    return html`<div class=${key === 'open_write_handles' && Number(value) > 0 ? 'writing' : ''}>
      <strong>${value ?? missing}</strong><small>${label}</small>
    </div>`
  }

  private backup() {
    const state = this.value('backup_status')
    const started = this.value('backup_started')
    const previous = this.value('previous_backup_last_seen')
    if (!state && !previous) return nothing
    return html`<section class="backup">
      <div class="line">
        ${icon('database-clock-outline')}<b>Backup share</b>
        ${badge(state === 'none' ? 'Inactive' : readable(state), state === 'active' ? 'purple' : state === 'possible' ? 'amber' : '')}
        <span class="push"></span>
        ${state === 'active' && started ? html`<small title=${timestamp(started)}>Seen for ${duration(secondsSince(started, this.now))}</small>` : nothing}
        ${state === 'recent' ? html`<small>Last seen ${this.age(this.value('backup_last_seen'))}</small>` : nothing}
      </div>
      ${
        previous
          ? html`<details>
              <summary>
                Previous activity · ${duration(Number(this.value('previous_backup_duration')))} ·
                ${this.age(previous)}
              </summary>
              <small>First seen ${timestamp(this.value('previous_backup_started'))}</small>
              <small>Last seen ${timestamp(previous)}</small>
            </details>`
          : nothing
      }
    </section>`
  }

  private handles(items: Handle[]) {
    return items.map((h, i) => {
      const write = h.mode === 'read_write' || h.mode === 'write_only'
      return html`<div class="file ${h.backup === 'matched' ? 'marked' : ''}">
        <div class="line">
          ${icon('file-outline')}<span class="filename">${h.filename || 'Handle ' + (i + 1)}</span>
          ${h.backup ? badge(h.backup === 'matched' ? 'Backup' : 'Possible backup', 'purple') : nothing}
          ${badge(h.mode === 'read_write' ? 'Read/write' : readable(h.mode), write ? 'amber' : '')}
        </div>
        <small>Opened ${timestamp(h.opened)} · ${duration(secondsSince(h.opened, this.now))} open</small>
      </div>`
    })
  }

  private session(id: string, s: Session, handles: Handle[]) {
    const shares =
      Array.isArray(s.shares) && s.shares.length
        ? s.shares.join(' · ')
        : s.share_connections == null
          ? missing
          : countLabel(s.share_connections, 'share connection')
    const current = s.state === 'transferring' || s.open_handles > 0
    return html`<details class="session">
      <summary>
        <div class="line">
          ${icon('account-outline')}<b>${s.user || 'Session ' + id}</b>
          ${s.backup === 'active' || s.backup === 'possible' ? badge(s.backup === 'active' ? 'Backup' : 'Possible backup', 'purple') : nothing}
          ${s.write_handles > 0 ? badge(countLabel(s.write_handles, 'write handle'), 'amber') : nothing}
          <span class="push"></span><span class="status ${s.state}">${readable(s.state)}</span>
          ${icon('chevron-down')}
        </div>
        <small
          >${s.client ? s.client + ' · ' : ''}${shares} · ${duration(secondsSince(s.started, this.now))}
          connected</small
        >
      </summary>
      <div class="session-body">
        <div class="line">
          ${
            s.incoming_rate == null || s.outgoing_rate == null
              ? html`<small>Traffic shared or unavailable</small>`
              : html`<span>↓ ${rate(s.incoming_rate)}</span><span>↑ ${rate(s.outgoing_rate)}</span>`
          }
        </div>
        <small
          >Last activity ${current ? 'now' : this.age(s.last_activity)} ·
          ${s.open_files == null ? '' : countLabel(s.open_files, 'path') + ' · '}${s.open_handles == null ? missing : countLabel(s.open_handles, 'handle')}</small
        >
        ${this.handles(handles)}
      </div>
    </details>`
  }

  private sessions() {
    const entity = this.entity('sessions')
    const attrs = entity?.attributes
    const count = this.value('connected_sessions')
    if (attrs?.truncated) return html`<p>Session details exceed the MQTT size limit.</p>`
    if (count === '0' && this.value('open_handles') === '0') return html`<p>No connected sessions</p>`
    if (
      !this.value('sessions') ||
      !attrs?.sessions ||
      typeof attrs.sessions !== 'object' ||
      !Array.isArray(attrs.handles) ||
      Object.keys(attrs.sessions).length !== Number(count) ||
      attrs.handles.length !== Number(this.value('open_handles'))
    ) {
      return html`<p>Waiting for matching session details</p>`
    }
    const sessions = attrs.sessions as Record<string, Session>
    const groups = groupHandles(attrs.handles, sessions)
    const other = groups.get('') ?? []
    return html`
      <div class="caption">Sessions · ${count}</div>
      ${repeat(
        Object.entries(sessions).filter(([, s]) => s && typeof s === 'object'),
        ([id, s]) => this.config.server + '-' + id + '-' + s.started,
        ([id, s]) => this.session(id, s, groups.get(id) ?? []),
      )}
      ${
        other.length
          ? html`<details class="other">
              <summary>Shared or unmatched handles · ${other.length}</summary>
              ${this.handles(other)}
            </details>`
          : nothing
      }
    `
  }

  render() {
    if (!this.config || !this.hass) return nothing
    const health = this.entity('monitor_health')
    const at = health?.attributes.observed_at ?? health?.last_updated
    const age = secondsSince(at, this.now)
    const state = this.value('status')
    const offline =
      this.hass.connected === false ||
      !this.value('monitor_health') ||
      !this.entity('status') ||
      this.entity('status')?.state === 'unavailable'
    const stale = !Number.isFinite(age) || age > (this.config.stale_after ?? 140)
    const blocked = offline || stale || health?.state === 'samba_error'
    const label = offline
      ? 'Unavailable'
      : stale
        ? 'Stale data'
        : health?.state === 'healthy'
          ? 'Online'
          : readable(health?.state)
    return html`<ha-card
      ><article>
        <header class="line">
          <span class="server-icon">${icon('server-network')}</span>
          <div class="title">
            <h2>${this.config.name || this.config.server}</h2>
            <small
              ><i class=${label === 'Online' ? 'live' : ''}></i>${label} · Heartbeat
              ${this.age(at)}</small
            >
          </div>
          ${!blocked ? badge(readable(state), state) : nothing}
        </header>
        ${
          blocked
            ? html`<p class="notice">
                ${
                  !health
                    ? 'Missing ' + entityId(this.config, 'monitor_health')
                    : stale && !offline
                      ? 'Heartbeat overdue. Current activity is unknown.'
                      : 'Monitoring unavailable. Current activity is unknown.'
                }
              </p>`
            : html`
                <div class="stats">
                  ${this.metric('connected_users', 'Users')}${this.metric('active_sessions', 'Active sessions')}
                  ${this.metric('open_files', 'Open paths')}${this.metric('open_write_handles', 'Write handles')}
                </div>
                <section class="band">
                  <div class="rates">
                    ${this.bandwidth('incoming_rate', 'Incoming', true)}${this.bandwidth('outgoing_rate', 'Outgoing', false)}
                  </div>
                  ${this.history()}
                </section>
                <small class="last">Last activity · ${this.age(this.value('last_activity'))}</small>
                ${this.backup()} ${this.sessions()}
              `
        }
      </article></ha-card
    >`
  }
}

customElements.define('samba-monitor-card', SambaMonitorCard)
