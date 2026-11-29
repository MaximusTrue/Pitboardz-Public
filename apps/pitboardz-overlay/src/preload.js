const { contextBridge, ipcRenderer } = require('electron')

const modeArgument = process.argv.find((argument) =>
  argument.startsWith('--pitboardz-mode='),
)
const runtimeMode = modeArgument?.split('=')[1] ?? 'overlay'

contextBridge.exposeInMainWorld(
  'pitboardz',
  Object.freeze({
    getState: () => ipcRenderer.invoke('pitboardz:get-state'),
    requestUpdate: () => ipcRenderer.invoke('pitboardz:update'),
    setInteractive: (interactive) => ipcRenderer.send('pitboardz:interactive', Boolean(interactive)),
    setInputRegions: (regions) => ipcRenderer.send('pitboardz:regions', regions),
    quit: () => ipcRenderer.send('pitboardz:quit'),
    onState: (callback) => {
      const listener = (_event, state) => callback(state)
      ipcRenderer.on('pitboardz:state', listener)
      return () => ipcRenderer.removeListener('pitboardz:state', listener)
    },
    runtime: Object.freeze({
      mode: runtimeMode,
      platform: process.platform,
      electron: process.versions.electron,
      chromium: process.versions.chrome,
      node: process.versions.node,
    }),
  }),
)
