const surfaceBounds = Object.freeze({ width: 360, height: 400 })

function sendFrame(socket, image) {
  if (!socket || socket.destroyed || !socket.writable) return false
  const { width, height } = image.getSize()
  if (width < 1 || height < 1 || width > 1024 || height > 1024) return false
  // Drop intermediate repaints if the game cannot keep up. Never queue an
  // unbounded stream of bitmaps behind a stalled game/installer connection.
  if (socket.writableLength > 0) return false
  const pixels = image.toBitmap()
  if (pixels.length !== width * height * 4) return false
  socket.cork()
  socket.write(`${JSON.stringify({ type: 'frame', width, height })}\n`)
  socket.write(pixels)
  socket.uncork()
  return true
}

function forwardInput(webContents, events) {
  if (!Array.isArray(events)) return
  for (const event of events.slice(0, 128)) {
    if (!Number.isInteger(event.x) || !Number.isInteger(event.y)) continue
    const type = { 1: 'mouseMove', 2: 'mouseDown', 3: 'mouseUp' }[event.kind]
    if (!type) continue
    webContents.sendInputEvent({ type, x: event.x, y: event.y,
      ...(type === 'mouseMove' ? {} : { button: 'left', clickCount: 1 }) })
  }
}

function validRegions(regions) {
  return Array.isArray(regions) && regions.length <= 16 && regions.every(region =>
    region && ['x', 'y', 'width', 'height'].every(key => Number.isInteger(region[key]) && region[key] >= 0) &&
    region.x + region.width <= surfaceBounds.width && region.y + region.height <= surfaceBounds.height)
}

module.exports = { surfaceBounds, sendFrame, forwardInput, validRegions }
