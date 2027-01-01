'use strict'

const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { createHash } = require('node:crypto')
const { execFileSync } = require('node:child_process')
const { version } = require('./package.json')

const official = 'https://github.com/zixin947/ajk/releases/download'
const assetHosts = new Set(['github.com', 'release-assets.githubusercontent.com', 'objects.githubusercontent.com'])
const sha256 = data => createHash('sha256').update(data).digest('hex')

function target(platform, arch) {
  if (platform !== 'darwin' || !['x64', 'arm64'].includes(arch)) {
    throw new Error('仅支持 macOS Intel 和 Apple 芯片。其他版本见 https://github.com/zixin947/ajk/releases')
  }
  return 'darwin-' + (arch === 'x64' ? 'amd64' : 'arm64')
}

function download(base, name, file) {
  let url = new URL(base.href.replace(/\/$/, '') + '/v' + version + '/' + name)
  for (let i = 0; i <= 5; i++) {
    const allowed = base.href === official
      ? url.protocol === 'https:' && !url.port && assetHosts.has(url.hostname)
      : url.origin === base.origin
    if (!allowed || url.username || url.password) throw new Error('拒绝不可信的下载重定向')
    // curl resolves relative Location headers. Validate each destination before connecting.
    const env = { ...process.env }
    if (!env.https_proxy && !env.HTTPS_PROXY) env.https_proxy = env.http_proxy || env.HTTP_PROXY || ''
    if (!env.http_proxy && env.HTTP_PROXY) env.http_proxy = env.HTTP_PROXY
    const result = execFileSync('/usr/bin/curl', [
      '-q', '-g', '-sS', '--proto', '=' + url.protocol.slice(0, -1), '--max-time', '120',
      '-o', file, '-w', '%{http_code} %{redirect_url}', url.href
    ], { encoding: 'utf8', env })
    const status = result.slice(0, 3)
    if (status === '200') return
    if (!['301', '302', '303', '307', '308'].includes(status) || !result.slice(4)) {
      throw new Error(name + ' 下载失败，HTTP ' + status)
    }
    url = new URL(result.slice(4))
  }
  throw new Error('下载重定向次数过多')
}

function extract(archive, output) {
  // The release contains exactly one regular file. Never let tar write archive paths.
  const tar = flags => execFileSync('/usr/bin/tar', [flags, archive], { encoding: 'utf8' })
  if (tar('-tzf') !== 'ajk\n' || !tar('-tvzf').startsWith('-')) {
    throw new Error('归档必须仅包含普通文件 ajk')
  }
  const fd = fs.openSync(output, 'wx', 0o600)
  try {
    execFileSync('/usr/bin/tar', ['-xOzf', archive, 'ajk'], { stdio: ['ignore', fd, 'pipe'] })
    if (!fs.fstatSync(fd).size) throw new Error('归档中的 ajk 为空')
    fs.fchmodSync(fd, 0o755)
    fs.fsyncSync(fd)
  } finally {
    fs.closeSync(fd)
  }
}

function install() {
  const platform = target(process.platform, process.arch)
  const base = new URL((process.env.AJK_RELEASE_BASE_URL || official).replace(/\/+$/, ''))
  const local = base.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(base.hostname)
  if ((!local && base.protocol !== 'https:') || base.username || base.password || base.search || base.hash) {
    throw new Error('下载源仅支持 HTTPS 或本机 HTTP，不能包含凭据、查询或片段')
  }
  const root = process.env.XDG_CACHE_HOME
  const cache = root && path.isAbsolute(root) ? root : path.join(os.homedir(), 'Library', 'Caches')
  const dir = path.join(cache, 'ajk', sha256(base.href), version, platform)
  const binary = path.join(dir, 'ajk')
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 })
  const existing = fs.lstatSync(binary, { throwIfNoEntry: false })
  if (existing?.isFile() && existing.size && (existing.mode & 0o100)) return binary

  const tmp = fs.mkdtempSync(path.join(dir, '.install-'))
  try {
    const sums = path.join(tmp, 'SHA256SUMS')
    const name = 'ajk-' + platform + '.tar.gz'
    const archive = path.join(tmp, name)
    download(base, 'SHA256SUMS', sums)
    const rows = fs.readFileSync(sums, 'utf8').split(/\r?\n/).map(line => line.trim().split(/\s+/))
      .filter(row => row[1] === name)
    if (rows.length !== 1 || rows[0].length !== 2 || !/^[a-f0-9]{64}$/i.test(rows[0][0])) {
      throw new Error('缺少唯一有效的平台包校验值 ' + name)
    }
    download(base, name, archive)
    if (sha256(fs.readFileSync(archive)) !== rows[0][0].toLowerCase()) throw new Error('SHA256 校验失败')
    const output = path.join(tmp, 'ajk')
    extract(archive, output)
    fs.renameSync(output, binary)
    return binary
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
}

module.exports = { install, target }
if (require.main === module) {
  try {
    install()
  } catch (error) {
    console.warn('ajk 预下载失败，首次运行时将重试。', error.message)
  }
}
