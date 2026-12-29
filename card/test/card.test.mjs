import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { chromium } from 'playwright'

let browser
before(async () => {
  browser = await chromium.launch()
})
after(async () => {
  await browser?.close()
})

function fixture(server = 'lab') {
  const iso = (seconds) => new Date(Date.now() - seconds * 1000).toISOString()
  const sessions = {
    42: {
      user: 'archive',
      client: '192.0.2.8',
      shares: ['Vault'],
      started: iso(4532),
      state: 'transferring',
      open_files: 1,
      open_handles: 1,
      write_handles: 1,
      backup: 'active',
      incoming_rate: 124000000,
      outgoing_rate: 18500,
    },
    43: {
      started: iso(625),
      state: 'files_open',
      open_files: 1,
      open_handles: 1,
      share_connections: 2,
      write_handles: 0,
    },
  }
  const handles = [
    {
      filename: 'Nightly/Archive-01.vib',
      mode: 'read_write',
      opened: iso(604),
      candidate_sessions: ['42'],
      backup: 'matched',
    },
    { mode: 'read_only', opened: iso(350), candidate_sessions: ['43'] },
    { mode: 'write_only', opened: iso(200), candidate_sessions: ['42', '43'], backup: 'possible' },
  ]
  const values = {
    monitor_health: 'healthy',
    smb_status: 'transferring',
    connected_users: 2,
    connected_sessions: 2,
    active_sessions: 2,
    open_paths: 3,
    open_handles: 3,
    open_write_handles: 2,
    incoming_rate: 124000000,
    outgoing_rate: 18500,
    last_activity: iso(3),
    backup_status: 'active',
    backup_first_seen: iso(4532),
    previous_backup_first_seen: iso(93600),
    previous_backup_last_seen: iso(86400),
    previous_backup_duration: 7200,
    session_details: 2,
  }
  const states = {}
  for (const [key, value] of Object.entries(values)) {
    const attributes =
      key === 'monitor_health'
        ? { observed_at: iso(12) }
        : key === 'session_details'
          ? { sessions, handles }
          : {}
    states['sensor.samba_' + server + '_' + key] = { state: String(value), attributes }
  }
  return states
}

async function render(t, states, config = { server: 'lab' }, width = 480, dark = false) {
  const page = await browser.newPage({ viewport: { width, height: 1200 } })
  const errors = []
  if (process.env.DEBUG_CARD) {
    page.on('pageerror', (e) => console.log(e))
    page.on('console', (m) => console.log(m.text().slice(0, 300)))
  }
  page.on('pageerror', (e) => errors.push(e.message))
  t.after(async () => {
    await page.close()
    assert.deepEqual(errors, [])
  })
  await page.route('**/*', (route) =>
    route.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><html></html>' }),
  )
  await page.goto('http://dashboard.test/')
  await page.setContent(`<style>
  body{margin:6px;background:${dark ? '#12181e' : '#f2f5f7'};--primary-text-color:${dark ? '#f4f5f7' : '#182937'};--secondary-text-color:${dark ? '#b7c4cd' : '#536473'};--divider-color:${dark ? '#41505a' : '#dde4e7'}}
  ha-card{display:block;background:${dark ? '#202931' : 'white'};border-radius:14px}
  </style>`)
  await page.addScriptTag({ type: 'module', path: 'dist/samba-monitor-card.js' })
  await page.evaluate(
    async ({ states, config }) => {
      await customElements.whenDefined('samba-monitor-card')
      const card = document.createElement('samba-monitor-card')
      card.setConfig(config)
      card.hass = { states }
      document.body.append(card)
      await card.updateComplete
    },
    { states, config },
  )
  return page
}

async function update(page, states) {
  await page.evaluate(async (states) => {
    const card = document.querySelector('samba-monitor-card')
    card.hass = { states }
    await card.updateComplete
  }, states)
}

for (const [width, dark] of [
  [480, false],
  [320, true],
]) {
  test('expandable backup and shared handles ' + width, async (t) => {
    const states = fixture()
    const page = await render(t, states, { server: 'lab', name: 'Storage' }, width, dark)
    const card = page.locator('ha-card')
    await page.locator('.session summary').first().click()
    assert.match(await card.innerText(), /118.26 MiB\/s/)
    assert.match(await card.innerText(), /Archive-01.vib/)
    await page.locator('.backup summary').click()
    assert.match(await card.innerText(), /First seen/)
    assert.match(await card.innerText(), /Last seen/)
    assert.equal(await card.locator('.file.marked').count(), 1)
    assert.equal(await card.locator('.file').count(), 3)
    if (process.env.CARD_PREVIEW) await card.screenshot({ path: '/tmp/card-' + width + '.png' })
    await page.locator('.session summary').last().click()
    await page.locator('.other summary').click()
    assert.match(await card.innerText(), /Traffic shared or unavailable/)
    assert.match(await card.innerText(), /Possible backup/)
    states['sensor.samba_lab_session_details'].attributes.handles[0].filename =
      '<img src=x onerror=alert(1)>' + 'x'.repeat(200)
    await update(page, states)
    assert.equal(await card.locator('img').count(), 0)
    assert.equal(await card.locator('.session[open]').count(), 2)
    assert.equal(await card.evaluate((el) => el.scrollWidth <= el.clientWidth), true)
  })
}

test('offline, stale, empty, partial and trimmed snapshots', async (t) => {
  const data = fixture()
  const page = await render(t, data)
  const card = page.locator('ha-card')
  const health = data['sensor.samba_lab_monitor_health']
  health.state = 'unavailable'
  await update(page, data)
  assert.doesNotMatch(await card.innerText(), /archive|Transferring/)
  health.state = 'healthy'
  health.attributes.observed_at = new Date(0).toISOString()
  await update(page, data)
  assert.match(await card.innerText(), /Stale data/)
  health.attributes.observed_at = new Date().toISOString()
  health.state = 'partial'
  data['sensor.samba_lab_session_details'].attributes = { truncated: true }
  await update(page, data)
  assert.match(await card.innerText(), /Partial/)
  assert.match(await card.innerText(), /size limit/)
  data['sensor.samba_lab_smb_status'].state = 'disconnected'
  data['sensor.samba_lab_connected_sessions'].state = '0'
  data['sensor.samba_lab_open_handles'].state = '0'
  data['sensor.samba_lab_session_details'].attributes = { sessions: {}, handles: [] }
  await update(page, data)
  assert.match(await card.innerText(), /No connected sessions/)
})

test('multiple servers, mapped entities and optional graph', async (t) => {
  const states = { ...fixture(), ...fixture('other') }
  states['sensor.custom_users'] = { state: '19', attributes: {} }
  states['sensor.samba_lab_smb_status'].state = 'idle'
  const page = await render(t, states, {
    server: 'other',
    entities: { connected_users: 'sensor.custom_users' },
    graph: true,
  })
  const card = page.locator('ha-card')
  assert.match(await card.innerText(), /19/)
  assert.match(await card.innerText(), /Transferring/)
  assert.match(await card.innerText(), /requires mini-graph-card/)
  await page.evaluate(() =>
    customElements.define(
      'mini-graph-card',
      class extends HTMLElement {
        setConfig(c) {
          this.textContent = c.entities.map((e) => e.entity).join(' ')
        }
      },
    ),
  )
  await page.waitForSelector('mini-graph-card')
  assert.match(await card.innerText(), /sensor.samba_other_incoming_rate/)
})

test(
  'installed mini-graph-card requests both histories',
  { skip: !process.env.MINI_GRAPH_BUNDLE },
  async (t) => {
    const states = fixture()
    for (const [id, s] of Object.entries(states)) {
      s.entity_id = id
      s.last_changed = s.last_updated = new Date().toISOString()
      s.attributes.unit_of_measurement = 'B/s'
    }
    const page = await render(t, states, { server: 'lab', graph: true })
    await page.evaluate(() => {
      const card = document.querySelector('samba-monitor-card')
      window.requests = []
      card.hass = {
        ...card.hass,
        language: 'en',
        locale: { language: 'en' },
        config: { time_zone: 'UTC' },
        themes: { darkMode: false },
        callApi: async (_, path) => {
          window.requests.push(path)
          const entity = Object.values(card.hass.states).find((s) => path.includes(s.entity_id))
          return [
            Array.from({ length: 180 }, (_, i) => ({
              ...entity,
              state: String(
                (path.includes('incoming') ? 1 : 0.4) *
                  1e7 *
                  (1 + Math.sin(i / 7)) *
                  (i % 40 < 30 ? 1 : 0),
              ),
              last_changed: new Date(Date.now() - (180 - i) * 120000).toISOString(),
            })),
          ]
        },
      }
    })
    await page.addScriptTag({ type: 'module', path: process.env.MINI_GRAPH_BUNDLE })
    await page.waitForFunction(() => window.requests.length >= 2, null, { timeout: 5000 })
    await page.waitForSelector('mini-graph-card svg path', { state: 'attached', timeout: 3000 })
    const calls = await page.evaluate(() => window.requests.join(' '))
    assert.match(calls, /incoming_rate/)
    assert.match(calls, /outgoing_rate/)
    if (process.env.CARD_PREVIEW)
      await page.locator('ha-card').first().screenshot({ path: '/tmp/card-graph.png', timeout: 2000 })
  },
)
