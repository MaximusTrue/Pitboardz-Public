const path = require('node:path')
const fs = require('node:fs')
const { createHash } = require('node:crypto')
const { PluginConnection } = require('./plugin-connection')
const { syncGameWindow } = require('./game-window')
const { surfaceBounds, sendFrame, forwardInput, validRegions } = require('./offscreen')

const { app, BrowserWindow, globalShortcut, screen, ipcMain } = require('electron')

app.setName('Pitboardz')

const toggleShortcut = 'Control+H'
const quitShortcut = 'Control+Shift+Q'
const isDeveloperMode = !app.isPackaged && process.argv.includes('--dev')
const standalonePreview = !app.isPackaged
// Software offscreen rendering avoids GPU readback for this small HTML panel.
if (!standalonePreview) {
  app.disableHardwareAcceleration()
  app.commandLine.appendSwitch('force-device-scale-factor', '1')
}

const iconPath = standalonePreview
  ? path.resolve(__dirname, '../../../assets/pitboardz_icon.png')
  : path.join(process.resourcesPath, 'pitboardz_icon.png')
const argumentValue = (name) => process.argv.find((argument) => argument.startsWith(`${name}=`))?.slice(name.length + 1)
const pipeName = argumentValue('--plugin-pipe')
const pipeToken = argumentValue('--plugin-token')
const plugin = new PluginConnection()
let latestState = { connected: false, updating: false, latestVersion: '', phase: 'idle', message: 'Development preview' }

// Keep preferences outside version folders and separate development from the game.
const installation = standalonePreview ? 'development' : createHash('sha256').update(path.dirname(path.dirname(app.getPath('exe'))).toLowerCase()).digest('hex').slice(0, 16)
app.setPath('userData', path.join(app.getPath('appData'), 'PitBoardz', `overlay-${installation}`))

function logOverlay(message) {
  try {
    fs.mkdirSync(app.getPath('userData'), { recursive: true })
    fs.appendFileSync(path.join(app.getPath('userData'), 'overlay.log'), `${new Date().toISOString()} ${message}\n`)
  } catch (error) {
    console.error('Could not write overlay log:', error)
  }
}

let overlayWindow = null
let gameWindow = null
let nativeRendering = false
let overlayVisible = true
let latestFrame = null
let frameRetry = null

function createOverlayWindow() {
  const primaryDisplay = screen.getPrimaryDisplay()
  const windowBounds = nativeRendering ? surfaceBounds : isDeveloperMode
    ? { width: 960, height: 600 }
    : primaryDisplay.bounds

  overlayWindow = new BrowserWindow({
    ...windowBounds,
    title: 'Pitboardz',
    icon: iconPath,
    show: false,
    frame: isDeveloperMode,
    transparent: !isDeveloperMode,
    backgroundColor: isDeveloperMode ? '#0f172a' : '#00000000',
    alwaysOnTop: !isDeveloperMode,
    focusable: isDeveloperMode,
    skipTaskbar: !isDeveloperMode,
    resizable: isDeveloperMode,
    movable: isDeveloperMode,
    minimizable: isDeveloperMode,
    maximizable: isDeveloperMode,
    fullscreenable: false,
    hasShadow: isDeveloperMode,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      offscreen: nativeRendering,
      backgroundThrottling: !nativeRendering,
      additionalArguments: [
        `--pitboardz-mode=${isDeveloperMode ? 'development' : 'overlay'}`,
      ],
    },
  })

  if (!isDeveloperMode) {
    overlayWindow.setAlwaysOnTop(true, 'screen-saver')
    overlayWindow.setIgnoreMouseEvents(true, { forward: true })
  }

  if (nativeRendering) {
    overlayWindow.webContents.setFrameRate(30)
    overlayWindow.webContents.on('paint', (_event, _dirty, image) => {
      fs.writeFileSync(path.join(app.getPath('userData'), 'offscreen-debug.png'), image.toPNG())
      latestFrame = image
      flushFrame()
    })
  }

  overlayWindow.webContents.on('will-navigate', (event) => event.preventDefault())
  overlayWindow.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))

  overlayWindow.once('ready-to-show', () => {
    if (!standalonePreview && !nativeRendering) syncGameWindow(overlayWindow, gameWindow, screen)
    showOverlayWindow()
    plugin.windowReady()
    logOverlay('Window ready and shown')
  })

  overlayWindow.webContents.on('render-process-gone', (_event, details) => {
    logOverlay(`Renderer exited: ${details.reason} (${details.exitCode})`)
  })
  overlayWindow.loadFile(path.join(__dirname, 'index.html')).catch((error) => {
    logOverlay(`Could not load overlay: ${error.stack || error}`)
    app.quit()
  })

  overlayWindow.on('closed', () => {
    overlayWindow = null
  })
}

function flushFrame() {
  if (!latestFrame || !nativeRendering) return
  if (sendFrame(plugin.socket, latestFrame)) latestFrame = null
  else if (!frameRetry) frameRetry = setTimeout(() => { frameRetry = null; flushFrame() }, 50)
}

function showOverlayWindow() {
  if (!overlayWindow) {
    return
  }

  overlayVisible = true
  if (nativeRendering) {
    plugin.sendCommand({ type: 'visible', visible: true })
    overlayWindow.webContents.startPainting()
    overlayWindow.webContents.invalidate()
    return
  }

  if (isDeveloperMode) {
    overlayWindow.show()
    return
  }

  overlayWindow.showInactive()
}

function toggleOverlayWindow() {
  if (!overlayWindow) {
    return
  }

  if (nativeRendering ? overlayVisible : overlayWindow.isVisible()) {
    overlayVisible = false
    if (nativeRendering) {
      plugin.sendCommand({ type: 'visible', visible: false })
      overlayWindow.webContents.stopPainting()
    }
    overlayWindow.hide()
    return
  }

  showOverlayWindow()
}

function publishState(state) {
  const phaseChanged = state.phase !== latestState.phase
  latestState = { ...state }
  overlayWindow?.webContents.send('pitboardz:state', latestState)
  // Once the game exits, retain the ordinary desktop window for installer progress.
  // Offscreen windows can still be shown as desktop windows; stop sending frames.
  if (nativeRendering && !state.connected) {
    nativeRendering = false
    latestFrame = null
    clearTimeout(frameRetry)
    frameRetry = null
    if (overlayWindow) overlayWindow.showInactive()
  }
  if (phaseChanged && ['downloading', 'preparing', 'waiting', 'installing', 'error'].includes(state.phase) && overlayWindow && !(nativeRendering ? overlayVisible : overlayWindow.isVisible())) showOverlayWindow()
}

plugin.on('state', publishState)
plugin.on('quit', () => app.quit())
plugin.on('input', events => {
  if (nativeRendering && overlayVisible && overlayWindow) forwardInput(overlayWindow.webContents, events)
})
plugin.on('game-window', (rectangle) => {
  gameWindow = rectangle
  if (!standalonePreview && !nativeRendering) syncGameWindow(overlayWindow, gameWindow, screen)
})

const validLaunch = standalonePreview || (
  typeof pipeName === 'string' && /^\\\\\.\\pipe\\pitboardz-[a-f0-9]{24}$/.test(pipeName) &&
  typeof pipeToken === 'string' && /^[a-f0-9]{64}$/.test(pipeToken)
)

if (!validLaunch || !app.requestSingleInstanceLock()) {
  logOverlay(validLaunch ? 'Another overlay instance is already running' : 'Launch rejected: missing or invalid plugin credentials')
  app.quit()
} else {
  app.on('second-instance', () => {
    if (overlayWindow && !overlayWindow.isVisible()) showOverlayWindow()
  })
  app.whenReady().then(async () => {
    if (process.platform === 'darwin') app.dock.setIcon(iconPath)
    if (!standalonePreview) await plugin.connect(pipeName, pipeToken)
    nativeRendering = !standalonePreview && plugin.nativeRendering
    logOverlay(`Render path: ${nativeRendering ? 'in-game OpenGL / offscreen HTML' : 'desktop window'}`)
    logOverlay(standalonePreview ? 'Development preview started' : 'Connected to plugin')
    ipcMain.handle('pitboardz:get-state', (event) => {
      if (event.sender !== overlayWindow?.webContents) return null
      return latestState
    })
    ipcMain.handle('pitboardz:update', (event) => {
      if (event.sender !== overlayWindow?.webContents || standalonePreview) return false
      return plugin.requestUpdate()
    })
    ipcMain.on('pitboardz:interactive', (event, interactive) => {
      if (event.sender !== overlayWindow?.webContents || isDeveloperMode || nativeRendering || typeof interactive !== 'boolean') return
      overlayWindow.setIgnoreMouseEvents(!interactive, { forward: true })
    })
    ipcMain.on('pitboardz:regions', (event, regions) => {
      if (event.sender !== overlayWindow?.webContents || !nativeRendering || !validRegions(regions)) return
      plugin.sendCommand({ type: 'regions', regions })
    })
    ipcMain.on('pitboardz:quit', (event) => {
      if (event.sender === overlayWindow?.webContents) app.quit()
    })
    createOverlayWindow()
    globalShortcut.register(toggleShortcut, toggleOverlayWindow)
    globalShortcut.register(quitShortcut, () => app.quit())
  }).catch((error) => {
    logOverlay(`Startup failed: ${error.stack || error}`)
    console.error('Could not connect to the PitBoardz plugin:', error)
    app.quit()
  })
}

app.on('will-quit', () => {
  clearTimeout(frameRetry)
  plugin.close()
  globalShortcut.unregisterAll()
})

app.on('window-all-closed', () => {
  app.quit()
})
