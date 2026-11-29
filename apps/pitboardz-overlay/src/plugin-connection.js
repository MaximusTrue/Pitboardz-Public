const { EventEmitter } = require('node:events')
const fs = require('node:fs/promises')
const net = require('node:net')

const installerPhases = new Set(['preparing', 'waiting', 'installing', 'restarting'])

function processExists(processID) {
  if (!Number.isInteger(processID) || processID <= 0) return false
  try {
    process.kill(processID, 0)
    return true
  } catch (error) {
    return error.code === 'EPERM'
  }
}

// The renderer never receives pipe credentials, file paths, or installer URLs.
class PluginConnection extends EventEmitter {
  constructor() {
    super()
    this.snapshot = { connected: false, updating: false, latestVersion: '', version: '', phase: 'idle', message: 'Connecting to MX Bikes', bike: null }
    this.statusPath = null
    this.installing = false
    this.closed = false
    this.readingStatus = false
    this.lastStatusRead = Date.now()
  }

  connect(pipeName, token) {
    return new Promise((resolve, reject) => {
      let authenticated = false
      let buffer = ''
      this.socket = net.createConnection(pipeName)
      const timeout = setTimeout(() => {
        reject(new Error('The plugin did not complete the overlay handshake'))
        this.socket.destroy()
      }, 15000)
      this.socket.on('connect', () => this.socket.write(`${token}\n`))
      this.socket.on('error', (error) => {
        if (!authenticated) reject(error)
      })
      this.socket.on('data', (chunk) => {
        buffer += chunk.toString('utf8')
        if (buffer.length > 65536) { this.socket.destroy(); return }
        let newline = buffer.indexOf('\n')
        while (newline >= 0) {
          const line = buffer.slice(0, newline)
          buffer = buffer.slice(newline + 1)
          try {
            const message = JSON.parse(line)
            if (!authenticated) {
              if (message.type !== 'hello' || typeof message.statusPath !== 'string' || !Number.isInteger(message.gamePID) || !processExists(message.gamePID)) {
                throw new Error('Invalid plugin handshake')
              }
              authenticated = true
              clearTimeout(timeout)
              this.statusPath = message.statusPath
              this.nativeRendering = message.nativeRendering === true
              this.snapshot.version = message.version
              this.snapshot.connected = true
              this.snapshot.message = 'Connected to MX Bikes'
              this.poller = setInterval(() => void this.refreshStatus(), 250)
              resolve()
            } else if (message.type === 'input') {
              this.emit('input', message.events)
            } else if (message.type === 'state') {
              this.emit('game-window', message.gameWindow)
              this.snapshot.latestVersion = typeof message.latestVersion === 'string' ? message.latestVersion : ''
              this.snapshot.updating = message.updating === true
              const bike = message.bike
              this.snapshot.bike = bike && typeof bike.name === 'string' && bike.name.trim()
                ? {
                    id: typeof bike.id === 'string' ? bike.id : '',
                    name: bike.name.trim(),
                    numberOfGears: Number.isInteger(bike.numberOfGears) && bike.numberOfGears > 0 ? bike.numberOfGears : null,
                    maxRPM: Number.isInteger(bike.maxRPM) && bike.maxRPM > 0 ? bike.maxRPM : null,
                  }
                : null
            }
            this.emit('state', this.snapshot)
          } catch (error) {
            if (!authenticated) reject(error)
            this.socket.destroy()
            return
          }
          newline = buffer.indexOf('\n')
        }
      })
      this.socket.on('close', () => {
        clearTimeout(timeout)
        this.snapshot.connected = false
        this.snapshot.bike = null
        if (!authenticated) reject(new Error('The plugin connection closed'))
        else void this.refreshStatus(true)
      })
    })
  }

  async refreshStatus(disconnected = false) {
    if (this.closed || !this.statusPath) return
    if (this.readingStatus) {
      if (disconnected) this.pendingDisconnect = true
      return
    }
    this.readingStatus = true
    try {
      const status = JSON.parse(await fs.readFile(this.statusPath, 'utf8'))
      this.lastStatusRead = Date.now()
      this.snapshot.phase = status.phase
      this.snapshot.message = status.message
      this.snapshot.bytes = status.bytes || 0
      this.snapshot.total = status.total || 0
      if (this.snapshot.connected && ['idle', 'error', 'downloading', 'launching'].includes(status.phase)) this.installing = false
      if (installerPhases.has(status.phase) && processExists(status.installerPID)) this.installing = true
      if (status.phase === 'restarting' || status.phase === 'complete') {
        this.emit('state', this.snapshot)
        this.emit('quit')
        return
      }
      if (installerPhases.has(status.phase) && !processExists(status.installerPID)) {
        this.snapshot.phase = 'error'
        this.snapshot.message = 'The installer stopped unexpectedly. Run the downloaded installer again to retry.'
        this.snapshot.updating = false
      }
      if (!this.snapshot.connected && !this.installing) this.emit('quit')
      else this.emit('state', this.snapshot)
    } catch (error) {
      if (!this.snapshot.connected && !this.installing) this.emit('quit')
      else if (Date.now() - this.lastStatusRead > 5000) {
        this.snapshot.phase = 'error'
        this.snapshot.message = 'Update progress is unavailable. Check the installer window.'
        this.emit('state', this.snapshot)
      }
    } finally {
      this.readingStatus = false
      if (this.pendingDisconnect) {
        this.pendingDisconnect = false
        void this.refreshStatus(true)
      }
    }
  }

  requestUpdate() {
    if (!this.snapshot.connected || this.snapshot.updating || !this.snapshot.latestVersion) return false
    this.snapshot.updating = true
    this.snapshot.phase = 'downloading'
    this.snapshot.message = 'Starting update'
    this.socket.write('update\n')
    this.emit('state', this.snapshot)
    return true
  }

  windowReady() {
    if (this.snapshot.connected) this.socket.write('ready\n')
  }

  sendCommand(command) {
    if (this.snapshot.connected && this.socket?.writable && !this.socket.destroyed) {
      this.socket.write(`${JSON.stringify(command)}\n`)
    }
  }

  close() {
    this.closed = true
    clearInterval(this.poller)
    this.socket?.destroy()
  }
}

module.exports = { PluginConnection }
