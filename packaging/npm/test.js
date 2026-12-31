'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const os = require('node:os')
const http = require('node:http')
const { execFileSync, spawn } = require('node:child_process')
const { createHash } = require('node:crypto')
const { target } = require('./install')
const { version } = require('./package.json')

test('平台与发布文件名', () => {
  assert.equal(target('darwin', 'x64'), 'darwin-amd64')
  assert.equal(target('darwin', 'arm64'), 'darwin-arm64')
  assert.throws(() => target('linux', 'x64'), /仅支持 macOS/)
  assert.throws(() => target('darwin', 'ia32'), /仅支持 macOS/)
})

test('本地 Release', { skip: process.platform !== 'darwin' }, async t => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'ajk-test-'))
  const pkg = path.join(home, 'pkg')
  fs.mkdirSync(pkg)
  for (const file of ['bin', 'install.js', 'package.json']) {
    fs.cpSync(path.join(__dirname, file), path.join(pkg, file), { recursive: true })
  }
  fs.chmodSync(pkg, 0o555)
  t.after(() => {
    fs.chmodSync(pkg, 0o755)
    fs.rmSync(home, { recursive: true, force: true })
  })
  const name = 'ajk-' + target(process.platform, process.arch) + '.tar.gz'
  const prefix = '/v' + version + '/'
  const requests = []
  let mode
  fs.writeFileSync(path.join(home, 'ajk'), `#!/bin/sh
touch "$HOME/ran"
if [ "$1" = signal ]; then kill -TERM $$; fi
printf '%s\\n' "$@"
echo err >&2
cat
exit 23
`)
  const pack = (...args) => execFileSync('/usr/bin/tar', ['-czf', '-', ...args, 'ajk'],
    { cwd: home, env: { ...process.env, COPYFILE_DISABLE: '1' } })
  const good = pack()
  const traversal = pack('-s', ',^ajk$,../ajk,')
  const server = http.createServer((req, res) => {
    requests.push(req.url)
    const file = mode === 'traversal' ? traversal : good
    if (req.url === prefix + 'SHA256SUMS') {
      const digest = mode === 'bad' ? '0'.repeat(64) : createHash('sha256').update(file).digest('hex')
      res.end(digest + '  ' + (mode === 'missing' ? 'other' : name) + '\n')
    } else if (req.url === prefix + name) {
      res.writeHead(302, { Location: mode === 'escape' ? 'http://127.0.0.1:1/' : '/asset' })
      res.end()
    } else if (req.url === '/asset') res.end(file)
    else res.writeHead(404).end()
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  t.after(() => server.close())
  const env = { ...process.env, HOME: home, XDG_CACHE_HOME: path.join(home, 'cache'),
    AJK_RELEASE_BASE_URL: 'http://127.0.0.1:' + server.address().port }
  const run = (...args) => execute(process.execPath, ...args)
  function execute(command, ...args) {
    return new Promise((resolve, reject) => {
      const child = spawn(command, args, { cwd: pkg, env })
      let out = '', err = ''
      child.stdout.on('data', data => { out += data })
      child.stderr.on('data', data => { err += data })
      child.on('error', reject)
      child.on('close', (code, signal) => resolve({ code, signal, out, err }))
      child.stdin.end('input')
    })
  }
  const cli = 'bin/ajk.js'
  for (const [scenario, reason] of [
    ['bad', /SHA256 校验失败/], ['missing', /平台包/], ['traversal', /归档/], ['escape', /重定向/]
  ]) {
    await t.test(scenario, async () => {
      mode = scenario
      const result = await run(cli)
      assert.equal(result.code, 1, result.err)
      assert.match(result.err, reason)
      assert.ok(!fs.existsSync(path.join(home, 'ran')))
      const root = path.join(env.XDG_CACHE_HOME, 'ajk')
      const dir = path.join(root, fs.readdirSync(root)[0], version, target(process.platform, process.arch))
      assert.deepEqual(fs.readdirSync(dir), [])
    })
  }
  assert.equal((await run('install.js')).code, 0)
  mode = 'ok'
  requests.length = 0
  const result = await run(cli, 'a b', '--version')
  assert.deepEqual(result, { code: 23, signal: null, out: 'a b\n--version\ninput', err: 'err\n' })
  assert.deepEqual(requests, [prefix + 'SHA256SUMS', prefix + name, '/asset'])
  assert.equal((await run(cli, 'signal')).signal, 'SIGTERM')
  assert.equal(requests.length, 3)
  env.XDG_CACHE_HOME = path.join(home, 'preload')
  assert.equal((await run('install.js')).err, '')
  assert.equal((await run(cli)).code, 23)
  assert.equal(requests.length, 6)

  await t.test('离线 npm 全局安装和 npx', async () => {
    Object.assign(env, {
      NPM_CONFIG_USERCONFIG: path.join(home, 'empty'),
      NPM_CONFIG_CACHE: path.join(home, 'npm-cache'),
      NPM_CONFIG_OFFLINE: 'true',
      XDG_CACHE_HOME: path.join(home, 'global')
    })
    const packed = execFileSync('npm', ['pack', '--silent', '--pack-destination', home],
      { cwd: __dirname, env, encoding: 'utf8' }).trim()
    const archive = path.join(home, packed)
    const prefix = path.join(home, 'prefix')
    const installed = await execute('npm', 'i', '-g', '--prefix', prefix, '--ignore-scripts', archive)
    assert.equal(installed.code, 0, installed.err)
    assert.equal(requests.length, 6)
    const global = await execute(path.join(prefix, 'bin', 'ajk'), '--help')
    assert.equal(global.code, 23, global.err)
    assert.equal(requests.length, 9)
    env.XDG_CACHE_HOME = path.join(home, 'npx')
    const npx = await execute('npx', '--yes', '--package=' + archive, 'ajk', '--help')
    assert.equal(npx.code, 23, npx.err)
    assert.equal(npx.out, '--help\ninput')
    assert.equal(requests.length, 12)
  })
})
