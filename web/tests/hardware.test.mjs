import { test } from 'node:test'
import assert from 'node:assert/strict'
import { coreClocks, clockLabel, hardwareSearch, isFresh, memoryDetails, memorySize, powerLines, topology } from '../src/hardware.ts'

test('hardware labels keep capacity, optional memory speed and rated speed separate', () => {
  assert.equal(memorySize(16 * 2 ** 30), '16 GiB')
  assert.equal(memorySize(512 * 2 ** 20), '512 MiB')
  assert.equal(memorySize(0), '')
  assert.equal(memoryDetails({ modules: [{ type: 'DDR5', rated_mt: 6400 }] }), 'DDR5')
  assert.equal(memoryDetails({ modules: [{ reported_mhz: 2667 }] }), '')
  const h = { machine: 'rack-12', physical_cores: 6, logical_cpus: 12, memory_bytes: 16 * 2 ** 30,
    cpu_model: 'Processor X', modules: [
      { type: 'DDR4', configured_mt: 3200, rated_mt: 3600 }, { type: 'DDR4', configured_mt: 2667 }, { slot: 'Slot 3' },
    ] }
  assert.equal(topology(h), '6 核 / 12 线程')
  assert.equal(memoryDetails(h), 'DDR4 · 部分配置 2667 / 3200 MT/s')
  for (const part of ['Processor X', 'rack-12', '16 GiB', 'Slot 3', 'DDR4', '2667', '3600']) assert.ok(hardwareSearch(h).includes(part))
  assert.equal(hardwareSearch(), '')
})

test('dynamic clocks, power domains and gaps preserve units and real zeroes', () => {
  assert.equal(clockLabel(800), '800 MHz')
  assert.equal(clockLabel(2641), '2.64 GHz')
  for (const v of [null, undefined, -1, 0, Infinity, NaN]) assert.equal(clockLabel(v), '')
  const rows = powerLines({ battery_charge: 5, package: 40, system: 77.504, dram: 0, cpu: NaN, other: 33, battery_discharge: -5 })
  assert.deepEqual(rows.map(r => r.text), ['77.5 W', '40 W', '0 W', '5 W'])
  assert.equal(powerLines({ battery_discharge: 19 })[0].name, '电池放电')
  assert.equal(powerLines({ cpu: .001 })[0].text, '<0.01 W')
  assert.deepEqual(powerLines(), [])
})

test('per-core details preserve missing last rows and order logical CPUs numerically', () => {
  const rows = coreClocks(['cpu1', 'cpu10', 'cpu2', 'cpu0'], [[2100, null], [1900], [2222, 2221], []])
  assert.deepEqual(rows.map(r => r.id), ['cpu0', 'cpu1', 'cpu2', 'cpu10'])
  assert.deepEqual(rows.map(r => r.mhz), [null, null, 2221, 1900])
})

test('old, explicitly stale and future readings expire with the collection cadence', () => {
  assert.equal(isFresh(undefined, 99), false)
  assert.equal(isFresh({ at: 100 }, 115), true)
  assert.equal(isFresh({ at: 100 }, 116), false)
  assert.equal(isFresh({ at: 100 }, 160, 20), true)
  assert.equal(isFresh({ at: 100, update_every: 20 }, 160, 1), true)
  assert.equal(isFresh({ at: 100, update_every: 1 }, 116, 20), false)
  assert.equal(isFresh({ at: 100, update_every: 20 }, 161, 1), false)
  assert.equal(isFresh({ at: 100, stale: true }, 101, 20), false)
  assert.equal(isFresh({ at: 100 }, 94), false)
})
