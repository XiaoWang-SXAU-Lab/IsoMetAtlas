import test from 'node:test'
import assert from 'node:assert/strict'
import { createRefreshGate } from '../src/refreshGate.js'

function deferred() {
  let resolve
  const promise = new Promise((r) => {
    resolve = r
  })
  return { promise, resolve }
}

test('a slow response for job A cannot overwrite job B', async () => {
  const gate = createRefreshGate()
  let selectedId = 'A'
  const applied = []

  async function refresh(id, wait) {
    const token = gate.begin()
    await wait.promise
    // This is the same check App.vue performs after every await.
    if (!gate.isCurrent(token) || selectedId !== id) return
    applied.push(`job:${id}`, `log:${id}`)
  }

  const slowA = deferred()
  const fastB = deferred()
  const refreshA = refresh('A', slowA)
  selectedId = 'B'
  const refreshB = refresh('B', fastB)

  slowA.resolve()
  await refreshA
  assert.deepEqual(applied, [])

  fastB.resolve()
  await refreshB
  assert.deepEqual(applied, ['job:B', 'log:B'])
})

test('a newer refresh for the same job wins', async () => {
  const gate = createRefreshGate()
  let selectedId = 'A'
  const applied = []
  const first = deferred()
  const second = deferred()

  async function refresh(wait) {
    const token = gate.begin()
    await wait.promise
    if (!gate.isCurrent(token) || selectedId !== 'A') return
    applied.push('stale-or-current')
  }

  const a = refresh(first)
  const b = refresh(second)
  second.resolve()
  await b
  first.resolve()
  await a
  assert.deepEqual(applied, ['stale-or-current'])
})

test('invalidate drops requests that were in flight at unmount', async () => {
  const gate = createRefreshGate()
  let selectedId = 'A'
  const wait = deferred()
  let applied = false

  async function refresh() {
    const token = gate.begin()
    await wait.promise
    if (!gate.isCurrent(token)) return
    applied = true
  }

  const pending = refresh()
  gate.invalidate()
  wait.resolve()
  await pending
  assert.equal(applied, false)
})
