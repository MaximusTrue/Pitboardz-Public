const path = require('node:path')
const filesystem = require('node:fs')
const DevelopmentApp = require('./scripts/development-app')

const version = filesystem.readFileSync(path.resolve(__dirname, '../../VERSION'), 'utf8').trim()
if (!/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/.test(version)) {
  throw new Error('VERSION must contain a version in X.Y.Z format')
}

module.exports = {
  hooks: {
    readPackageJson: async (_config, packageJson) => ({ ...packageJson, version }),
    packageAfterExtract: async (_config, buildPath, _electronVersion, platform) => {
      if (platform !== 'win32') return
      const localesPath = path.join(buildPath, 'locales')
      const keptLocales = new Set(['en-US.pak', 'zh-CN.pak', 'es.pak'])
      for (const locale of keptLocales) {
        await filesystem.promises.access(path.join(localesPath, locale))
      }
      for (const locale of await filesystem.promises.readdir(localesPath)) {
        if (locale.endsWith('.pak') && !keptLocales.has(locale)) {
          await filesystem.promises.unlink(path.join(localesPath, locale))
        }
      }
    },
    packageAfterCopy: async (_config, buildPath) => {
      const packagePath = path.join(buildPath, 'package.json')
      const packageJson = JSON.parse(filesystem.readFileSync(packagePath, 'utf8'))
      filesystem.writeFileSync(packagePath, `${JSON.stringify({ ...packageJson, version }, null, 2)}\n`)
    },
  },
  plugins: [new DevelopmentApp({})],
  packagerConfig: {
    asar: true,
    icon: path.resolve(__dirname, '../../assets/pitboardz'),
    extraResource: [path.resolve(__dirname, '../../assets/pitboardz_icon.png')],
    appVersion: version,
    ignore: [/^\/scripts(?:\/|$)/, /^\/test(?:\/|$)/, /^\/src\/tailwind\.css$/, /^\/README\.md$/, /^\/bun\.lock$/],
  },
  makers: [
    {
      name: '@electron-forge/maker-zip',
      platforms: ['darwin', 'linux', 'win32'],
    },
  ],
}
