import test from 'node:test'
import assert from 'node:assert/strict'
import { announcementEventBlock } from './announcement-events.js'

const now = 1795856400
const active = (overrides = {}) => ({ allowed: true, startsAt: now - 60, endsAt: now + 60, checkedAt: now, ...overrides })

test('Somente confirmação atual do servidor libera eventos em andamento', () => {
  for (const kind of ['war-zero', 'war-second', 'raids', 'games', 'cwl']) {
    assert.equal(announcementEventBlock(kind, { [kind]: active() }, now), '')
    assert.ok(announcementEventBlock(kind, {}, now))
    assert.ok(announcementEventBlock(kind, undefined, now))
    assert.ok(announcementEventBlock(kind, { [kind]: active({ allowed: 'true' }) }, now))
    assert.ok(announcementEventBlock(kind, { [kind]: active({ allowed: false }) }, now))
  }
})

test('Preparação e dados não verificáveis permanecem bloqueados até nova confirmação', () => {
  const preparation = { allowed: false, reason: 'A guerra ainda está em preparação.', startsAt: now + 20, endsAt: now + 500, checkedAt: now }
  assert.equal(announcementEventBlock('war-zero', { 'war-zero': preparation }, now), preparation.reason)
  assert.equal(announcementEventBlock('war-zero', { 'war-zero': preparation }, now + 30), preparation.reason)
  const failure = { allowed: false, reason: 'Não foi possível conferir a guerra na API.', checkedAt: now }
  assert.equal(announcementEventBlock('war-zero', { 'war-zero': failure }, now), failure.reason)
  assert.ok(announcementEventBlock('raids', { raids: active({ endsAt: undefined }) }, now))
  assert.ok(announcementEventBlock('games', { games: active({ checkedAt: undefined }) }, now))
  assert.ok(announcementEventBlock('cwl', { cwl: active({ startsAt: now + 60, endsAt: now + 20 }) }, now))
})

test('Horário inicial é inclusivo e término bloqueia imediatamente entre consultas', () => {
  const availability = { raids: active({ startsAt: now, endsAt: now + 30 }) }
  assert.match(announcementEventBlock('raids', availability, now - 1), /não está válida/)
  assert.equal(announcementEventBlock('raids', availability, now), '')
  assert.equal(announcementEventBlock('raids', availability, now + 29), '')
  assert.match(announcementEventBlock('raids', availability, now + 30), /terminou/)
  assert.match(announcementEventBlock('raids', { raids: active({ startsAt: now + 1 }) }, now), /Aguarde o início/)
})

test('Segundo ataque respeita o instante de liberação após doze horas e a decisão do servidor', () => {
  const warStart = now - 12 * 3600
  const eligible = { 'war-second': active({ startsAt: warStart + 12 * 3600, checkedAt: now - 1 }) }
  assert.match(announcementEventBlock('war-second', eligible, now - 1), /Aguarde o início/)
  assert.equal(announcementEventBlock('war-second', eligible, now), '')
  const blocked = { 'war-second': { ...eligible['war-second'], allowed: false, reason: 'Liberado após 12 horas de guerra.' } }
  assert.equal(announcementEventBlock('war-second', blocked, now + 5), 'Liberado após 12 horas de guerra.')
})

test('Confirmação expirada ou relógio inválido não deixa envios habilitados', () => {
  const availability = { games: active({ startsAt: now - 3600, endsAt: now + 3600 }) }
  assert.equal(announcementEventBlock('games', availability, now + 60), '')
  assert.match(announcementEventBlock('games', availability, now + 61), /expirou/)
  assert.match(announcementEventBlock('games', { games: active({ checkedAt: now + 1 }) }, now), /não está válida/)
  for (const value of [undefined, null, NaN, Infinity, '1795856400']) assert.ok(announcementEventBlock('games', availability, value))
  for (const field of ['startsAt', 'endsAt', 'checkedAt']) {
    for (const value of [null, NaN, Infinity, '1795856400', 0, -1]) assert.ok(announcementEventBlock('games', { games: active({ [field]: value }) }, now))
  }
})

test('Avisos personalizados não dependem da disponibilidade dos eventos', () => {
  assert.equal(announcementEventBlock('custom', undefined, now), '')
  assert.equal(announcementEventBlock('custom', { custom: { allowed: false, reason: 'Evento encerrado.' } }, now + 1000), '')
  assert.equal(announcementEventBlock('custom', {}, null), '')
})
