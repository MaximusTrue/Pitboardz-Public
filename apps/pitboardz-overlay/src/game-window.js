// The plugin owns the game process and supplies its current client rectangle.
// Keep geometry in the main process and convert physical pixels for mixed DPI.
function syncGameWindow(overlayWindow, gameWindow, screen) {
  if (!overlayWindow || !gameWindow) return
  if (!['x', 'y', 'width', 'height'].every((key) => Number.isInteger(gameWindow[key]))) return
  if (gameWindow.width <= 0 || gameWindow.height <= 0) return

  const bounds = screen.screenToDipRect(null, {
    x: gameWindow.x, y: gameWindow.y, width: gameWindow.width, height: gameWindow.height,
  })
  const previous = overlayWindow.getBounds()
  if (['x', 'y', 'width', 'height'].some((key) => previous[key] !== bounds[key])) {
    overlayWindow.setBounds(bounds)
  }
  // A fullscreen transition can recreate the game window above our existing one.
  // Restore stacking without taking focus or undoing the user's Ctrl+H choice.
  if (gameWindow.foreground === true && overlayWindow.isVisible()) overlayWindow.moveTop()
}

module.exports = { syncGameWindow }
