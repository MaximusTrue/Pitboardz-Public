const filesystem = require('node:fs/promises')
const path = require('node:path')
const { createHash } = require('node:crypto')
const { execFileSync } = require('node:child_process')
const { PluginBase } = require('@electron-forge/plugin-base')

module.exports = class DevelopmentApp extends PluginBase {
  name = 'pitboardz-development-app'

  async startLogic() {
    if (process.platform !== 'darwin') return false

    const sourceBundle = path.resolve(require('electron'), '../../..')
    const iconPath = path.resolve(__dirname, '../../../assets/pitboardz.icns')
    const sourceInfo = await filesystem.readFile(path.join(sourceBundle, 'Contents/Info.plist'))
    const iconData = await filesystem.readFile(iconPath)
    const cacheKey = createHash('sha256')
      .update(sourceBundle).update(sourceInfo).update(iconData)
      .update(await filesystem.readFile(__filename)).digest('hex').slice(0, 16)
    const cacheRoot = path.resolve(__dirname, '../out/development')
    const cachePath = path.join(cacheRoot, cacheKey)
    const executablePath = path.join(cachePath, 'Pitboardz.app/Contents/MacOS/Pitboardz')

    try {
      await filesystem.access(executablePath)
      return executablePath
    } catch (error) {
      if (error.code !== 'ENOENT') throw error
    }

    await filesystem.mkdir(cacheRoot, { recursive: true })
    const stagingPath = await filesystem.mkdtemp(path.join(cacheRoot, 'staging-'))
    try {
      const bundlePath = path.join(stagingPath, 'Pitboardz.app')
      await filesystem.cp(sourceBundle, bundlePath, { recursive: true, verbatimSymlinks: true })
      const infoPath = path.join(bundlePath, 'Contents/Info.plist')
      for (const field of ['CFBundleName', 'CFBundleDisplayName', 'CFBundleExecutable']) {
        execFileSync('/usr/bin/plutil', ['-replace', field, '-string', 'Pitboardz', infoPath])
      }
      execFileSync('/usr/bin/plutil', ['-replace', 'CFBundleIdentifier', '-string', 'com.pitboardz.development', infoPath])
      await filesystem.rename(path.join(bundlePath, 'Contents/MacOS/Electron'), path.join(bundlePath, 'Contents/MacOS/Pitboardz'))
      await filesystem.writeFile(path.join(bundlePath, 'Contents/Resources/electron.icns'), iconData)
      await filesystem.rename(stagingPath, cachePath)
    } finally {
      await filesystem.rm(stagingPath, { recursive: true, force: true })
    }

    // Forge supplies the source app path and preview arguments when it launches this binary.
    return executablePath
  }
}
