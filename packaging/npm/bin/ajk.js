#!/usr/bin/env node
'use strict'

const { spawn } = require('node:child_process')
const { install } = require('../install')

function fail(error) {
  console.error('ajk:', error.message)
  process.exitCode = 1
}

try {
  const child = spawn(install(), process.argv.slice(2), { stdio: 'inherit' })
  const handlers = new Map()
  for (const signal of ['SIGHUP', 'SIGINT', 'SIGTERM', 'SIGQUIT']) {
    const forward = () => child.kill(signal)
    handlers.set(signal, forward)
    process.on(signal, forward)
  }
  child.once('error', fail)
  child.once('exit', (code, signal) => {
    for (const [name, handler] of handlers) process.off(name, handler)
    if (signal) process.kill(process.pid, signal)
    else process.exitCode = code
  })
} catch (error) {
  fail(error)
}
