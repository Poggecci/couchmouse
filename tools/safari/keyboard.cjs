const assert = require('node:assert/strict');
const { mkdirSync } = require('node:fs');
const path = require('node:path');
const { devices, webkit } = require('playwright');

async function waitFor(page, description, test) {
  const deadline = Date.now() + 5000;
  while (Date.now() < deadline) {
    if (await test()) return;
    await page.waitForTimeout(50);
  }
  assert.fail(`Did not observe ${description}`);
}

function activeField(page) {
  return page.evaluate(() => {
    let element = document.activeElement;
    while (element?.shadowRoot?.activeElement) {
      element = element.shadowRoot.activeElement;
    }
    if (!(element instanceof HTMLInputElement)) return null;
    const { y, width } = element.getBoundingClientRect();
    return { y, width };
  });
}

function editField(page, action) {
  return page.evaluate(action => {
    let field = document.activeElement;
    while (field?.shadowRoot?.activeElement) {
      field = field.shadowRoot.activeElement;
    }
    if (!(field instanceof HTMLInputElement)) throw new Error('No active keyboard field');
    if (action === 'blur') field.blur();
    else field.setSelectionRange(0, action === 'select-all' ? field.value.length : 0);
  }, action);
}

// This simulates the geometry reported to Flutter. The native Safari toolbar
// and software keyboard still need a device or iOS Simulator check.
function reportInset(page, size) {
  return page.evaluate(size => {
    const viewport = window.visualViewport;
    if (size === 0) {
      delete viewport.height;
    } else {
      const height = viewport.height - size;
      Object.defineProperty(viewport, 'height', { configurable: true, value: height });
    }
    viewport.dispatchEvent(new Event('resize'));
  }, size);
}

module.exports = async function checkKeyboard(pairingUrl, artifacts) {
  mkdirSync(artifacts, { recursive: true });
  const browser = await webkit.launch();
  const page = await browser.newPage({
    ...devices['iPhone 13'],
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 1,
  });
  const errors = [];
  const sent = [];
  const received = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('websocket', socket => {
    socket.on('framesent', ({ payload }) => sent.push(JSON.parse(payload)));
    socket.on('framereceived', ({ payload }) => received.push(payload));
  });
  const keySent = usage => sent.some(frame =>
    frame.type === 'keyboard' && frame.keys.slice(2).includes(usage));
  const screenshot = (name) => page.screenshot({
    path: path.join(artifacts, `${name}.png`),
  });
  try {
    const origin = new URL(pairingUrl).origin;
    const [pairing] = await Promise.all([
      page.waitForResponse(response =>
        response.url() === origin + '/pair' && response.request().method() === 'POST'),
      page.goto(pairingUrl),
    ]);
    assert.equal(pairing.status(), 204);
    await page.waitForURL(origin + '/');
    await waitFor(page, 'paired WebSocket', () => received.includes('pong'));

    await page.touchscreen.tap(358, 28);
    await page.waitForTimeout(200);
    assert.equal(await activeField(page), null, 'Tray should wait for a tap on the editor');
    await page.touchscreen.tap(190, 753);
    await waitFor(page, 'visible editor focus', async () => {
      const field = await activeField(page);
      return field?.y > 500 && field.width > 150;
    });
    await reportInset(page, 320);
    await waitFor(page, 'editor above keyboard inset', async () => (await activeField(page))?.y < 505);
    await screenshot('keyboard-inset');
    await reportInset(page, 0);
    await waitFor(page, 'editor after zero inset', async () => (await activeField(page))?.y > 650);

    await editField(page, 'select-all');
    await page.keyboard.insertText('a');
    await waitFor(page, 'first character after replacing the marker', () => keySent(0x04));
    await editField(page, 'start');
    await page.keyboard.insertText('c');
    await waitFor(page, 'character before the marker', () => keySent(0x06));
    await page.keyboard.insertText('é');
    await waitFor(page, 'Unicode text', () =>
      sent.some(frame => frame.type === 'text' && frame.text === 'é'));
    await page.keyboard.press('Backspace');
    await waitFor(page, 'Backspace', () => keySent(0x2a));

    await editField(page, 'blur');
    await page.touchscreen.tap(192, 753);
    await waitFor(page, 'refocus after blur', async () => (await activeField(page)) !== null);
    await page.keyboard.insertText('b');
    await waitFor(page, 'typing after refocus', () => keySent(0x05));
    await page.touchscreen.tap(30, 819);
    await waitFor(page, 'explicit keyboard hide', async () => (await activeField(page)) === null);
    assert.deepEqual(errors, []);
  } catch (error) {
    await screenshot('keyboard-failure').catch(() => {});
    throw error;
  } finally {
    await browser.close();
  }
};
