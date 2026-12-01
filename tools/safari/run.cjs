const assert = require('node:assert/strict');
const { execFileSync, spawn } = require('node:child_process');
const { mkdtempSync, rmSync, rmdirSync } = require('node:fs');
const { tmpdir } = require('node:os');
const path = require('node:path');
const { createInterface } = require('node:readline');
const { parseArgs } = require('node:util');

const root = path.resolve(__dirname, '../..');
const desktop = path.join(root, 'cheeseboard');

async function main() {
  const [, , mode, ...args] = process.argv;
  assert.ok(mode === 'check' || mode === 'serve', 'Use npm run check or npm run serve');
  const { values } = parseArgs({
    args,
    options: { bind: { type: 'string' }, host: { type: 'string' } },
  });
  if (mode === 'check' && (values.bind || values.host)) {
    throw new Error('The automated check runs on loopback. Use serve for a custom address.');
  }
  const check = mode === 'check' ? require('./keyboard.cjs') : null;
  const bind = values.bind ?? (check ? '127.0.0.1:0' : '127.0.0.1:8788');
  const temp = mkdtempSync(path.join(tmpdir(), 'couchmouse-safari-'));
  const executable = path.join(temp, process.platform === 'win32' ? 'fixture.exe' : 'fixture');
  let receiver;
  let closed;
  let interrupted = false;
  const interrupt = () => {
    interrupted = true;
    receiver?.kill();
  };
  process.once('SIGINT', interrupt);
  process.once('SIGTERM', interrupt);
  try {
    execFileSync('go', ['test', '-c', '-tags', 'safari_fixture', '-o', executable], {
      cwd: desktop,
      stdio: 'inherit',
    });
    if (interrupted) return;
    receiver = spawn(executable, [
      '-test.run=^TestSafariFixture$', '-test.v',
      `-safari-bind=${bind}`, `-safari-host=${values.host ?? ''}`,
    ], {
      cwd: desktop,
      stdio: ['ignore', 'pipe', 'inherit'],
      windowsHide: true,
    });
    closed = new Promise(resolve => receiver.once('close', resolve));
    const receipts = new Set();
    const ready = new Promise((resolve, reject) => {
      receiver.once('error', reject);
      receiver.once('close', code => reject(new Error(`Safari fixture exited (${code})`)));
      const output = createInterface({ input: receiver.stdout });
      output.on('line', line => {
        if (line.startsWith('SAFARI_READY ')) {
          const pairingUrl = line.slice('SAFARI_READY '.length);
          if (!check) console.log(`Open in Safari: ${pairingUrl}`);
          resolve(pairingUrl);
        } else {
          if (line.startsWith('KEY ') || line.startsWith('TEXT ')) receipts.add(line);
          console.log(line);
        }
      });
    });
    const pairingUrl = await ready;
    if (check) {
      await check(pairingUrl, path.join(root, 'build', 'safari'));
      for (const receipt of ['KEY 04 true', 'KEY 04 false', 'KEY 06 true',
        'TEXT "é"', 'KEY 2a true', 'KEY 05 true']) {
        assert.ok(receipts.has(receipt), `Receiver did not record ${receipt}`);
      }
      assert.ok(![...receipts].some(line => line.includes('\u2060')),
        'The editor marker reached the receiver');
      console.log('Safari keyboard check passed.');
    } else {
      console.log('The fixture approves pairing and records keys. Press Ctrl+C to stop.');
      const exitCode = await closed;
      if (!interrupted && exitCode !== 0) {
        throw new Error(`Safari fixture exited (${exitCode})`);
      }
    }
  } catch (error) {
    if (!interrupted) throw error;
  } finally {
    process.removeListener('SIGINT', interrupt);
    process.removeListener('SIGTERM', interrupt);
    if (receiver) {
      receiver.kill();
      await closed;
    }
    rmSync(executable, { force: true });
    rmdirSync(temp);
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
