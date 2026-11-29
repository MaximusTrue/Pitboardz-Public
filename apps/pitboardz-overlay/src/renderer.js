const statusValue = document.querySelector('[data-status]')
const clockValue = document.querySelector('[data-clock]')
const runtimeValue = document.querySelector('[data-runtime]')
const bikeValue = document.querySelector('[data-bike]')
const connectionValue = document.querySelector('[data-connection]')

function updateClock() {
  clockValue.textContent = new Intl.DateTimeFormat(undefined, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  }).format(new Date())
}

const runtime = window.pitboardz.runtime

statusValue.textContent = runtime.mode === 'development' ? 'Development mode' : 'Overlay mode'
runtimeValue.textContent = `Electron ${runtime.electron} on ${runtime.platform}`
updateClock()
setInterval(updateClock, 1000)

const updateMessage = document.querySelector('[data-update-message]')
const updateProgress = document.querySelector('[data-update-progress]')
const updateButton = document.querySelector('[data-update-button]')
const closeButton = document.querySelector('[data-close-button]')

function renderState(state) {
  if (!state) return
  const connected = state.connected === true
  connectionValue.textContent = connected ? 'Connected to MX Bikes' : 'Disconnected'
  bikeValue.textContent = `Bike: ${connected && state.bike?.name ? state.bike.name : 'N/A'}`
  const downloading = state.phase === 'downloading'
  const busy = state.updating || ['preparing', 'waiting', 'installing', 'restarting'].includes(state.phase)
  statusValue.textContent = state.version ? `PitBoardz ${state.version}` : 'Development preview'
  // Idle messages may describe an old connection; only show messages for update phases.
  const hasUpdateMessage = ['downloading', 'launching', 'preparing', 'waiting', 'installing', 'restarting', 'complete', 'error'].includes(state.phase)
  updateMessage.textContent = hasUpdateMessage ? state.message || '' : ''
  if (state.latestVersion && state.phase === 'idle') updateMessage.textContent = `PitBoardz ${state.latestVersion} is available`
  updateButton.hidden = !state.latestVersion || !connected
  updateButton.disabled = busy
  updateButton.textContent = busy ? 'Updating…' : `Update to ${state.latestVersion} and restart game`
  updateProgress.hidden = !downloading
  if (downloading && state.total > 0) {
    updateProgress.max = state.total
    updateProgress.value = state.bytes
    updateMessage.textContent = `Downloading update: ${Math.floor(state.bytes / state.total * 100)}%`
  } else updateProgress.removeAttribute('value')
  publishInputRegions()
  updateMessage.hidden = !updateMessage.textContent
  closeButton.hidden = connected || state.phase !== 'error'
}

function publishInputRegions() {
  const regions = [...document.querySelectorAll('[data-interactive]')]
    .filter(element => !element.hidden && !element.disabled)
    .map(element => {
      const bounds = element.getBoundingClientRect()
      return { x: Math.floor(bounds.x), y: Math.floor(bounds.y), width: Math.ceil(bounds.width), height: Math.ceil(bounds.height) }
    })
  window.pitboardz.setInputRegions(regions)
}
new ResizeObserver(publishInputRegions).observe(document.body)

window.pitboardz.onState(renderState)
window.pitboardz.getState().then(renderState)
updateButton.addEventListener('click', () => void window.pitboardz.requestUpdate())
closeButton.addEventListener('click', () => window.pitboardz.quit())

let isInteractive = false
function setInteractive(interactive) {
  if (interactive === isInteractive) return
  isInteractive = interactive
  window.pitboardz.setInteractive(interactive)
}
// Forwarded mouse moves let only the buttons accept input; the HUD stays click-through.
document.addEventListener('mousemove', (event) => setInteractive(event.target instanceof Element && Boolean(event.target.closest('[data-interactive]'))))
document.addEventListener('mouseleave', () => setInteractive(false))
window.addEventListener('blur', () => setInteractive(false))
