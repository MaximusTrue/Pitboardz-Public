const { test } = require('node:test')
const assert = require('node:assert/strict')
const { syncGameWindow } = require('../src/game-window')

test('follows a game on a secondary display using DIP coordinates', () => {
  let updated
  let raised = false
  const overlay = {
    getBounds: () => ({ x: 0, y: 0, width: 1920, height: 1080 }),
    setBounds: (bounds) => { updated = bounds },
    isVisible: () => true,
    moveTop: () => { raised = true },
  }
  const physical = { x: -2560, y: 100, width: 2560, height: 1440, foreground: true }
  const logical = { x: -1707, y: 67, width: 1707, height: 960 }
  syncGameWindow(overlay, physical, {
    screenToDipRect: (window, rectangle) => {
      assert.equal(window, null)
      assert.deepEqual(rectangle, { x: -2560, y: 100, width: 2560, height: 1440 })
      return logical
    },
  })
  assert.deepEqual(updated, logical)
  assert.equal(raised, true)
})

test('does not show a user-hidden overlay or resize unchanged bounds', () => {
  const bounds = { x: 10, y: 20, width: 1000, height: 700 }
  const overlay = {
    getBounds: () => bounds,
    setBounds: () => assert.fail('unnecessary resize'),
    isVisible: () => false,
    moveTop: () => assert.fail('hidden overlay was raised'),
  }
  syncGameWindow(overlay, { ...bounds, foreground: true }, { screenToDipRect: () => bounds })
})

test('ignores missing or invalid game geometry during startup and minimization', () => {
  for (const rectangle of [null, {}, { x: 0, y: 0, width: 0, height: 100 }, { x: NaN, y: 0, width: 100, height: 100 }]) {
    syncGameWindow({}, rectangle, { screenToDipRect: () => assert.fail('invalid geometry accepted') })
  }
})
