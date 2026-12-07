// Uses synthetic API responses only; no production authentication or upstream I/O.
const fs = require('node:fs');
const path = require('node:path');
const http = require('node:http');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const { chromium } = require(require.resolve('playwright', {
  paths: [process.env.PLAYWRIGHT_MODULE_PATH, root, path.join(root, 'frontend')].filter(Boolean),
}));
const dist = path.join(root, 'backend/internal/web/dist');
const output = path.join(root, '.build/video-port-ui/settings');
fs.mkdirSync(output, { recursive: true });
const timestamp = '2026-11-09T01:00:00Z';
const group = { id: 99, name: 'Video fixture', platform: 'openai', status: 'active',
  rate_multiplier: 1, subscription_type: 'standard', is_exclusive: false, account_count: 1,
  created_at: timestamp, updated_at: timestamp, video_pricing_mode: 'per_request',
  video_max_inflight_per_user: 5, video_rate_independent: true, video_rate_multiplier: 0.8,
  video_per_request_price_480p: 0.5, video_per_request_price_720p: 1, video_per_request_price_1080p: 2,
  video_price_rules: [{model: 'video-model', quality: 'high', mode: 'per_second', unit_price: 0.2, resolution: '1080p', min_duration: 1, max_duration: 10}],
  video_model_prices: {}, allowed_model_providers: [], model_routing: {}, supported_scopes: [],
};
const account = { id: 99, name: 'Video account fixture', platform: 'openai', type: 'apikey',
  status: 'active', schedulable: true, concurrency: 10, priority: 100, rate_multiplier: 1,
  credentials: { api_key: 'sk-synthetic-invalid', base_url: 'https://provider.invalid', video_protocol: 'openai_video' },
  extra: { video_concurrency: 3 }, group_ids: [99], groups: [group], created_at: timestamp, updated_at: timestamp,
};
const user = {id: 99, email: 'synthetic@example.invalid', username: 'Synthetic', role: 'admin', status: 'active',
  balance: 100, concurrency: 10, allowed_groups: [], created_at: timestamp, updated_at: timestamp};
const server = http.createServer((request, response) => {
  const filename = path.resolve(dist, '.' + decodeURIComponent(new URL(request.url, 'http://localhost').pathname));
  if (!filename.startsWith(dist + path.sep)) return response.writeHead(400).end();
  const target = fs.existsSync(filename) && fs.statSync(filename).isFile() ? filename : path.join(dist, 'index.html');
  response.setHeader('Content-Type', {'.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html', '.svg': 'image/svg+xml'}[path.extname(target)] || 'application/octet-stream');
  fs.createReadStream(target).pipe(response);
});
async function checkFit(locator) {
  assert(await locator.evaluate(element => element.scrollWidth <= element.clientWidth + 1), 'Video settings must fit their container');
  const overflow = await locator.locator('input,select,textarea,button').evaluateAll(elements => elements.filter(element => {
    const box = element.getBoundingClientRect(), parent = element.parentElement.getBoundingClientRect();
    return box.width && (box.right > parent.right + 2 || box.left < parent.left - 2);
  }).map(element => element.outerHTML.slice(0, 100)));
  assert.deepEqual(overflow, []);
}
(async () => {
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const base = 'http://127.0.0.1:' + server.address().port;
  const browser = await chromium.launch({headless: true, ...(process.env.PLAYWRIGHT_CHANNEL ? {channel: process.env.PLAYWRIGHT_CHANNEL} : {})});
  const results = [];
  try {
    for (const width of [1440, 390, 320]) {
      for (const section of ['groups', 'accounts']) {
        const context = await browser.newContext({viewport: {width, height: 1000}, locale: 'zh-CN'});
        const errors = [], writes = [];
        await context.addInitScript(({user}) => {
          localStorage.setItem('auth_token', 'synthetic-browser-fixture');
          localStorage.setItem('auth_user', JSON.stringify(user));
          localStorage.setItem('sub2api_locale', 'zh');
          localStorage.setItem('admin_guide_99_admin_v4_interactive', 'true');
        }, {user});
        await context.route('**/*', async route => {
          const req = route.request(), url = new URL(req.url()), p = url.pathname;
          if (url.origin !== base) return route.abort();
          if (!p.startsWith('/api/')) return route.continue();
          let data = {};
          if (p.endsWith('/auth/me')) data = {...user, run_mode: 'standard'};
          else if (p.includes('public')) data = {site_name: 'Video verification', custom_menu_items: [], registration_enabled: false, feature_flags: {subscription: false}};
          else if (p === '/api/v1/admin/groups/99' || p === '/api/v1/admin/accounts/99') {
            data = p.includes('accounts') ? account : group;
            if (req.method() !== 'GET') writes.push({p, body: req.postDataJSON()});
          } else if (/\/groups\/all$/.test(p)) data = [group];
          else if (/\/groups$/.test(p)) data = {items: [group], total: 1, page: 1, page_size: 20, pages: 1};
          else if (/\/accounts$/.test(p)) data = {items: [account], total: 1, page: 1, page_size: 20, pages: 1};
          else if (/\/models$/.test(p)) data = {models: []};
          else if (/\/all$|proxies|announcements|notices|subscriptions|bindings/.test(p)) data = [];
          else if (/balance|usage|concurrency|health|stats|options/.test(p)) data = {};
          return route.fulfill({status: 200, contentType: 'application/json', body: JSON.stringify({code: 0, data})});
        });
        const page = await context.newPage();
        page.on('pageerror', error => errors.push(error.message));
        await page.goto(base + '/admin/' + section, {waitUntil: 'networkidle'});
        await page.getByRole('button', {name: '编辑', exact: true}).first().click();
        const target = page.getByTestId(section === 'groups' ? 'async-video-group' : 'video-protocol-settings');
        await target.waitFor();
        await target.scrollIntoViewIfNeeded();
        if (section === 'groups') {
          assert.equal(await target.getByLabel('异步视频计费模式').inputValue(), 'per_request');
          assert.equal(await target.getByLabel('每用户视频在途上限（0 为不限）').inputValue(), '5');
          const rules = target.getByTestId('video-price-rules');
          assert.equal(await rules.getByLabel('画质', {exact: true}).inputValue(), 'high');
          await rules.getByRole('button', {name: 'JSON 模式', exact: true}).click();
          const json = rules.locator('textarea');
          assert.equal(JSON.parse(await json.inputValue())[0].quality, 'high');
          await json.fill('[{"model":"*","quality":"standard","mode":"per_request","unit_price":0}]');
          await rules.getByRole('button', {name: '表单模式', exact: true}).click();
          assert.equal(await rules.getByLabel('画质', {exact: true}).inputValue(), 'standard');
          await target.getByLabel('每用户视频在途上限（0 为不限）').fill('0');
        } else {
          assert.equal(await target.getByLabel('接口协议').inputValue(), 'openai_video');
          assert.equal(await target.getByLabel('视频在途上限（0 为不限）').inputValue(), '3');
          await target.getByLabel('接口协议').selectOption('json_video');
          await target.getByLabel('协议映射 JSON').fill(JSON.stringify({submit_path: '/jobs', query_path: '/jobs/{id}', task_id_path: 'id', status_path: 'status', url_path: 'url'}));
          await target.getByLabel('视频在途上限（0 为不限）').fill('7');
        }
        await checkFit(target);
        await page.screenshot({path: path.join(output, `${section}-${width}.png`)});
        assert.deepEqual(errors, []);
        const modal = page.getByRole('dialog');
        await modal.locator('.modal-footer button[type="submit"]').click();
        await page.waitForTimeout(400);
        assert.equal(writes.length, 1, JSON.stringify({section, errors, modalText: await modal.allTextContents()}));
        const body = writes[0].body;
        if (section === 'groups') {
          assert.equal(body.video_max_inflight_per_user, 0);
          assert.equal(body.video_price_rules[0].quality, 'standard');
          assert.equal(body.video_price_rules[0].unit_price, 0);
        } else {
          assert.equal(body.credentials.video_protocol, 'json_video');
          assert.equal(body.extra.video_concurrency, 7);
          assert.equal(body.credentials.api_key, 'sk-synthetic-invalid');
        }
        assert.deepEqual(errors, []);
        results.push({section, width, passed: true, syntheticWrites: writes.length});
        await context.close();
      }
    }
    fs.writeFileSync(path.join(output, 'result.json'), JSON.stringify({passed: true, results}, null, 2));
    console.log(JSON.stringify({passed: true, scenarios: results.length, output}));
  } finally {
    await browser.close();
    await new Promise(resolve => server.close(resolve));
  }
})().catch(error => {console.error(error); server.close(); process.exitCode = 1;});
