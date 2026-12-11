// Films a command in a terminal: runs it, presses keys, and draws what is on
// screen at any moment as a picture. Made for judging motion frame by frame,
// and for the pictures in docs/.
//
//   node film.mjs script.json out [options]
//
//   --every MS     a frame every MS milliseconds (default 100)
//   --at MS,MS     only these moments; -1 is the end
//   --from, --to   the part to draw, in milliseconds
//   --sheet N      also put all frames into sheet.png, N next to each other
//   --size PX      font size (default 14); 28 for sharp pictures
//
// It writes 00000.png and so on, text.txt with every frame as text, and
// recording.json with the raw output. Given a recording.json in place of a
// script, it draws that again. A script looks like this:
//
//   {
//     "command": ["go", "run", "./internal/testenv/demo", "deployer", "deploy"],
//     "columns": 90, "rows": 30,
//     "background": "#0b1a1e",
//     "env": { "DEPLOYER_MOTION": "off" },
//     "keys": [
//       [{ "after": "enter accept", "wait": 500 }, "enter"],
//       [300, "right"],
//       [1000, { "columns": 60, "rows": 20 }]
//     ]
//   }
//
// Each entry of keys waits, for a time or until a text appears, and then
// presses a key, types text or { "file": "its content" }, or resizes the window.
// Commands run in the repository's root.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import pty from 'node-pty'
import { chromium } from 'playwright-core'

const here = path.dirname(fileURLToPath(import.meta.url))
// node-pty ships its helper without the permission to run it.
for (const helper of fs.globSync(path.join(here, 'node_modules/node-pty/prebuilds/*/spawn-helper'))) fs.chmodSync(helper, 0o755)

const named = { enter: '\r', esc: '\x1b', tab: '\t', up: '\x1b[A', down: '\x1b[B', right: '\x1b[C', left: '\x1b[D', backspace: '\x7f', 'ctrl+c': '\x03' }
const sleep = ms => new Promise(done => setTimeout(done, ms))
const plain = text => text.replace(/\x1b\][^\x07\x1b]*(\x07|\x1b\\)/g, '').replace(/\x1b\[[0-9;?<>=]*[a-zA-Z]/g, '')

const [scriptFile, out, ...flags] = process.argv.slice(2)
if (!out) {
  console.error('usage: node film.mjs script.json out [--every MS] [--at MS,MS] [--from MS] [--to MS] [--sheet N] [--size PX]')
  process.exit(2)
}
const flag = (name, otherwise) => {
  const at = flags.indexOf('--' + name)
  return at < 0 ? otherwise : flags[at + 1]
}
const script = { columns: 80, rows: 24, background: '#0b1a1e', env: {}, keys: [], limit: 60000, ...JSON.parse(fs.readFileSync(scriptFile, 'utf8')) }

const recording = script.events ? script : await record()
fs.rmSync(out, { recursive: true, force: true })
fs.mkdirSync(out, { recursive: true })
fs.writeFileSync(path.join(out, 'recording.json'), JSON.stringify(recording))
console.log(`exit ${recording.exit} after ${recording.events.at(-1)[0]} ms`)
await draw(recording)

// record runs the command and returns its output: [ms, text] for output,
// and [ms, '', {columns, rows}] where the window changed its size. Its keys are
// [ms, what was pressed].
async function record() {
  const terminal = pty.spawn(script.command[0], script.command.slice(1), {
    name: 'xterm-256color', cols: script.columns, rows: script.rows, cwd: path.resolve(here, '../..'),
    env: { ...process.env, COLORTERM: 'truecolor', NO_COLOR: undefined, ...script.env },
  })
  const start = Date.now()
  const events = [], keys = []
  let text = '', exit
  const channel = at => script.background.slice(at, at + 2).repeat(2)
  terminal.onData(data => {
    events.push([Date.now() - start, data])
    text += data
    // Answer as a terminal does: the background color, and what it is.
    if (data.includes('\x1b]11;?')) terminal.write(`\x1b]11;rgb:${channel(1)}/${channel(3)}/${channel(5)}\x1b\\`)
    if (/\x1b\[0?c/.test(data)) terminal.write('\x1b[?62;22c')
  })
  terminal.onExit(e => { exit = e.exitCode })

  for (const [wait, action] of script.keys) {
    if (typeof wait === 'number') {
      await sleep(wait)
    } else {
      const late = Date.now() + script.limit
      while (exit === undefined && !plain(text).includes(wait.after) && Date.now() < late) await sleep(20)
      await sleep(wait.wait ?? 0)
    }
    if (exit !== undefined) break
    if (action.columns) {
      terminal.resize(action.columns, action.rows)
      events.push([Date.now() - start, '', action])
    } else {
      keys.push([Date.now() - start, action])
      terminal.write(action.file ? fs.readFileSync(action.file, 'utf8') : named[action] ?? action)
    }
  }
  const late = Date.now() + script.limit
  while (exit === undefined && Date.now() < late) await sleep(20)
  if (exit === undefined) terminal.kill()
  await sleep(50)
  const { columns, rows, background } = script
  return { columns, rows, background, exit: exit ?? 'never', keys, events }
}

// draw plays a recording in xterm.js and takes pictures of it.
async function draw({ columns, rows, background, events }) {
  const browser = await chromium.launch({ channel: 'chrome' })
  const page = await browser.newPage({ viewport: { width: 4000, height: 3000 } })
  const file = name => path.join(here, 'node_modules/@xterm', name)
  await page.setContent(`<style>${fs.readFileSync(file('xterm/css/xterm.css'))}
    body { margin: 0; background: ${background} } #screen { display: inline-block; padding: 14px } .xterm-viewport { overflow: hidden !important }</style><div id="screen"></div>`)
  for (const name of ['xterm/lib/xterm.js', 'addon-webgl/lib/addon-webgl.js', 'addon-unicode11/lib/addon-unicode11.js']) await page.addScriptTag({ path: file(name) })
  await page.evaluate(({ columns, rows, background, size }) => {
    const dark = parseInt(background.slice(1, 3), 16) < 128
    const colors = dark
      ? { foreground: '#e6edee', red: '#ff6b6b', green: '#5fd68b', yellow: '#f2b84b', cyan: '#4fd1e8', brightBlack: '#6f8389' }
      : { foreground: '#10262c', red: '#b91c1c', green: '#15803d', yellow: '#a05a00', cyan: '#0e7490', brightBlack: '#6b7f85' }
    window.term = new Terminal({
      cols: columns, rows, scrollback: 0, fontSize: size, fontFamily: 'SF Mono, Menlo, Cascadia Mono, DejaVu Sans Mono, monospace',
      allowProposedApi: true, theme: { background, cursor: colors.foreground, ...colors },
    })
    term.open(document.getElementById('screen'))
    term.loadAddon(new Unicode11Addon.Unicode11Addon())
    term.unicode.activeVersion = '11'
    term.loadAddon(new WebglAddon.WebglAddon({ preserveDrawingBuffer: true })) // Draws lines without gaps.
  }, { columns, rows, background, size: Number(flag('size', 14)) })

  const end = events.at(-1)[0] + 100
  let moments = []
  if (flag('at')) {
    moments = flag('at').split(',').map(Number).map(ms => ms < 0 ? end : ms)
  } else {
    for (let ms = Number(flag('from', 0)); ms <= Number(flag('to', end)); ms += Number(flag('every', 100))) moments.push(ms)
  }
  const texts = [], pictures = []
  let next = 0
  for (const [n, ms] of moments.entries()) {
    for (; next < events.length && events[next][0] <= ms; next++) {
      await page.evaluate(([, text, size]) => new Promise(done => {
        if (size) term.resize(size.columns, size.rows)
        term.write(text, done)
      }), events[next])
    }
    await page.evaluate(() => new Promise(done => {
      const painted = term.onRender(() => { painted.dispose(); requestAnimationFrame(() => requestAnimationFrame(done)) })
      term.refresh(0, term.rows - 1)
    }))
    const picture = await page.locator('#screen').screenshot({ path: path.join(out, String(n).padStart(5, '0') + '.png') })
    pictures.push(`<figure><img src="data:image/png;base64,${picture.toString('base64')}"><figcaption>${Math.round(ms)} ms</figcaption></figure>`)
    texts.push(`== ${Math.round(ms)} ms\n` + await page.evaluate(() => {
      const { active } = term.buffer
      return Array.from({ length: term.rows }, (_, y) => active.getLine(active.viewportY + y)?.translateToString(true) ?? '').join('\n').trimEnd()
    }))
  }
  fs.writeFileSync(path.join(out, 'text.txt'), texts.join('\n\n') + '\n')
  if (flag('sheet')) {
    const sheet = await browser.newPage({ viewport: { width: 2400, height: 800 } })
    await sheet.setContent(`<style>body { margin: 8px; display: grid; grid-template-columns: repeat(${Number(flag('sheet'))}, 1fr); gap: 8px; background: #888; font: 12px sans-serif }
      figure { margin: 0 } img { width: 100%; display: block }</style>${pictures.join('')}`)
    await sheet.screenshot({ path: path.join(out, 'sheet.png'), fullPage: true })
  }
  console.log(`${moments.length} frames in ${out}`)
  await browser.close()
}
