const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { chromium } = require('playwright');

// Run against a production build, optionally passing its directory and browser channel.
const buildDir = path.resolve(process.argv[2] || path.join(__dirname, '../../static'));
const channel = process.argv[3] || 'msedge';
const mimeTypes = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' };

async function main() {
  const browser = await chromium.launch({ channel, headless: true });
  try {
    const page = await browser.newPage({ viewport: { width: 834, height: 650 } });
    const origin = 'http://search-results.test';
    await page.routeWebSocket(origin.replace('http:', 'ws:') + '/con?*', socket => {
      socket.onMessage(message => {
        if (message === 'REL:') socket.send('ply:{"action":"state","devices":[]}');
      });
    });
    await page.route('**/*', async route => {
      const url = new URL(route.request().url());
      if (url.origin !== origin) return route.abort();
      if (url.pathname.startsWith('/static/')) {
        const file = path.join(buildDir, url.pathname.slice('/static/'.length));
        const body = await fs.readFile(file).catch(() => null);
        return route.fulfill(body ? { body, contentType: mimeTypes[path.extname(file)] } : { status: 404 });
      }
      return route.fulfill({ json: url.pathname === '/cnf' ? { CustomCommand: [] } :
        url.pathname === '/stl' ? {} : [] });
    });
    await page.goto(origin + '/static/index.html');
    // Model the icon font's advance while keeping the fixture independent of its CDN.
    await page.addStyleTag({ content: '.search-result-reserve .v-icon::before { content: ""; display: inline-block; width: 12px; }' });
    await page.evaluate(async () => {
      const app = document.querySelector('.v-application').__vue__.$parent;
      await app._initialDataReady;
      app.options.forcetheme = 1;
      app.options.watchbutton = true;
      app.options.twentyEight = true;
      app.maintab = app.label.MAIN_TAB_SEARCH;
      const year = new Date().getFullYear();
      app.searchResults = [new Date(year - 1, 11, 31, 1, 5), new Date(year, 0, 2, 8, 5)].map((date, index) => ({
        Sid: 1, Eid: index + 1, Start: date.getTime() / 1000, End: date.getTime() / 1000 + 1800, Title: 'テスト番組',
      }));
    });
    const actions = page.locator('.search-result-row .search-result-actions').first();
    await actions.scrollIntoViewIfNeeded();
    await actions.hover();
    const button = actions.getByRole('button', { name: '視聴予約' });
    const cssColor = await button.evaluate(element => getComputedStyle(element).backgroundColor);
    assert.equal(cssColor, 'rgba(245, 215, 122, 0.94)');

    // A computed background can still disappear when Chromium paints an overflowing table cell.
    const screenshot = await button.screenshot({ animations: 'disabled' });
    const paintedColor = await page.evaluate(async data => {
      const image = new Image();
      image.src = 'data:image/png;base64,' + data;
      await image.decode();
      const canvas = document.createElement('canvas');
      canvas.width = image.width;
      canvas.height = image.height;
      const context = canvas.getContext('2d');
      context.drawImage(image, 0, 0);
      return Array.from(context.getImageData(5, 5, 1, 1).data);
    }, screenshot.toString('base64'));
    assert(paintedColor[0] > 210 && paintedColor[1] > 175 && paintedColor[2] < 160,
      'the browser paints a yellow watch reservation button: ' + paintedColor.join(','));
    assert(await actions.evaluate(cell => cell.scrollWidth <= cell.clientWidth), 'both buttons fit the action column');

    const dateTime = await page.locator('.search-result-datetime').evaluateAll(rows => rows.map(row =>
      [...row.children].map(value => ({ text: value.textContent.trim(), left: value.getBoundingClientRect().left,
        width: value.clientWidth, contentWidth: value.scrollWidth }))));
    assert.deepEqual(dateTime[0].map(value => value.text), ['日付', '時刻']);
    assert.match(dateTime[1][0].text, /^\d{4}年12月30日\(/);
    assert.match(dateTime[2][0].text, /^1月2日\(/);
    assert.equal(dateTime[1][1].text, '25:05～25:35');
    assert.equal(dateTime[2][1].text, '08:05～08:35');
    assert(dateTime.every(row => row[0].left === dateTime[0][0].left && row[1].left === dateTime[0][1].left),
      'date and time start at the same positions in the header and every result');
    assert(dateTime.every(row => row.every(value => value.contentWidth <= value.width)),
      'dates with a year and times both fit: ' + JSON.stringify(dateTime));
    console.log(channel + ' painted the watch button yellow and aligned the dates and times');
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
