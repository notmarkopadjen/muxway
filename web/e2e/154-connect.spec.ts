import { createHash, randomBytes } from 'node:crypto';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { alerts, HOST, SHELL0, shot, watchPage } from './fixtures';

// The consent page of the hub's MCP door: an assistant asks to read panes,
// the person signs in through the provider and picks what it gets. The
// assistant here is this spec; its redirect address is on a host nothing
// answers at, so the browser's way back is caught. The hub runs with
// --mcp and --mcp-write, and alice may read two panes and type into one.

const CONNECT = !!process.env.MX_CONNECT;
const REDIRECT = 'https://client.example.com/callback';
const HOSTILE =
  '<img src=x onerror=alert(1)><script>alert(2)</script> assistant with a very long name indeed';

async function register(request: APIRequestContext, name: string): Promise<string> {
  const res = await request.post('/oauth/register', {
    data: { client_name: name, redirect_uris: [REDIRECT] },
  });
  expect(res.status()).toBe(201);
  return ((await res.json()) as { client_id: string }).client_id;
}

// Sends the browser to /oauth/authorize as the assistant's site would.
async function ask(page: Page, baseURL: string, client: string): Promise<string> {
  const verifier = randomBytes(32).toString('base64url');
  const q = new URLSearchParams({
    response_type: 'code',
    client_id: client,
    redirect_uri: REDIRECT,
    state: 'st-1',
    code_challenge: createHash('sha256').update(verifier).digest('base64url'),
    code_challenge_method: 'S256',
    resource: `${baseURL}/mcp`,
  });
  await page.goto(`/oauth/authorize?${q}`);
  await expect(page).toHaveURL(/\/connect\//);
  return verifier;
}

// Where the hub sends the browser back to, caught before it leaves.
async function wayBack(page: Page): Promise<() => URL> {
  let seen = '';
  await page.route('https://client.example.com/**', (route) => {
    seen = route.request().url();
    return route.fulfill({ status: 200, contentType: 'text/plain', body: 'the assistant' });
  });
  return () => new URL(seen);
}

test('154 security: a hostile client name is text, nothing is ticked, and a token session cannot consent', async ({
  page,
  request,
  baseURL,
}, info) => {
  test.skip(!CONNECT, 'needs the hub with --mcp');
  await watchPage(page);
  const client = await register(request, HOSTILE);
  await ask(page, baseURL!, client);

  // Not signed in: the page says so and offers the provider, nothing else.
  await expect(page.getByTestId('provider-oidc')).toBeVisible();
  await expect(page.getByTestId('connect-allow')).toHaveCount(0);
  await page.getByTestId('provider-oidc').click();

  // Back from the provider, on to the consent that was asked for.
  await expect(page).toHaveURL(/\/connect\//);
  const name = page.getByTestId('connect-client');
  await expect(name).toHaveText(HOSTILE.slice(0, 64));
  await expect(page.getByTestId('connect').locator('img, script')).toHaveCount(0);
  await expect(page.getByTestId('connect-host')).toHaveText('client.example.com');
  await expect(page.getByTestId('connect-warn')).toContainText('leaves this hub');
  expect(await alerts(page)).toBe(0);

  const boxes = page.getByTestId('connect-pattern');
  await expect(boxes).toHaveCount(2);
  for (const box of await boxes.all()) await expect(box).not.toBeChecked();
  await expect(page.getByTestId('connect-allow')).toBeDisabled();
  await expect(page.getByTestId('connect-deny')).toBeEnabled();
  // What it may type into is her one write pattern, not ticked either,
  // under a warning of its own.
  const writes = page.getByTestId('connect-write-pattern');
  await expect(writes).toHaveCount(1);
  await expect(writes.first()).not.toBeChecked();
  await expect(page.getByTestId('connect-write-warn')).toContainText('a shell on their hosts');
  await shot(page, info, 'mcp-consent-hostile-name');
});

test('154 the consent: sign in, pick a pane, allow, and the assistant reads it; deny sends it back with nothing', async ({
  page,
  request,
  baseURL,
}, info) => {
  test.skip(!CONNECT, 'needs the hub with --mcp');
  const client = await register(request, 'example-assistant');
  const back = await wayBack(page);
  const verifier = await ask(page, baseURL!, client);
  await page.getByTestId('provider-oidc').click();
  await expect(page.getByTestId('connect-client')).toHaveText('example-assistant');
  await shot(page, info, 'mcp-consent');

  await page.getByTestId('connect-pattern').first().check();
  await expect(page.getByTestId('connect-allow')).toBeEnabled();
  await shot(page, info, 'mcp-consent-picked');
  await page.getByTestId('connect-allow').click();
  await page.waitForURL('https://client.example.com/**');
  const url = back();
  expect(url.searchParams.get('state')).toBe('st-1');
  const code = url.searchParams.get('code')!;
  expect(code.length).toBeGreaterThan(20);

  // The assistant's side: the code for a token, the token for the tools.
  const token = await request.post('/oauth/token', {
    form: {
      grant_type: 'authorization_code',
      code,
      code_verifier: verifier,
      client_id: client,
      redirect_uri: REDIRECT,
      resource: `${baseURL}/mcp`,
    },
  });
  expect(token.status()).toBe(200);
  const access = ((await token.json()) as { access_token: string }).access_token;
  const listing = await request.post('/mcp', {
    headers: { Authorization: `Bearer ${access}`, 'MCP-Protocol-Version': '2025-06-18' },
    data: {
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name: 'list_panes', arguments: {} },
    },
  });
  const text = ((await listing.json()) as { result: { content: { text: string }[] } }).result
    .content[0].text;
  expect(text).toContain(SHELL0);
  expect(text).not.toContain(`${HOST}/work/0.1`);

  // Asked again and denied: signed in already, straight to the question.
  await ask(page, baseURL!, client);
  const asked = page.url();
  await expect(page.getByTestId('connect-deny')).toBeVisible();
  await page.getByTestId('connect-deny').click();
  await page.waitForURL('https://client.example.com/**');
  expect(back().searchParams.get('error')).toBe('access_denied');
  expect(back().searchParams.get('code')).toBeNull();

  // The request is answered: its page has nothing left to ask.
  await page.goto(asked);
  await expect(page.getByTestId('connect-gone')).toBeVisible();
  await expect(page.getByTestId('connect-allow')).toHaveCount(0);
  await shot(page, info, 'mcp-consent-answered');
});

// One JSON-RPC call at /mcp as the assistant makes it.
async function rpc(request: APIRequestContext, access: string, method: string, params?: object) {
  const res = await request.post('/mcp', {
    headers: { Authorization: `Bearer ${access}`, 'MCP-Protocol-Version': '2025-06-18' },
    data: { jsonrpc: '2.0', id: 1, method, ...(params ? { params } : {}) },
  });
  return (await res.json()) as {
    result?: { tools?: { name: string }[]; content?: { text: string }[]; isError?: boolean };
    error?: { message: string };
  };
}

test('154 the consent to type: a pane ticked to type into, and the assistant types there and nowhere else', async ({
  page,
  request,
  baseURL,
}, info) => {
  test.skip(!CONNECT, 'needs the hub with --mcp');
  const client = await register(request, 'example-assistant');
  const back = await wayBack(page);
  const verifier = await ask(page, baseURL!, client);
  await page.getByTestId('provider-oidc').click();
  await expect(page.getByTestId('connect-client')).toHaveText('example-assistant');
  await expect(page.getByTestId('connect-write')).toContainText('what it may type into');
  await shot(page, info, 'mcp-consent-write');

  // A pane to type into does not stand in for one to read.
  await page.getByTestId('connect-write-pattern').first().check();
  await expect(page.getByTestId('connect-allow')).toBeDisabled();
  for (const box of await page.getByTestId('connect-pattern').all()) await box.check();
  await expect(page.getByTestId('connect-allow')).toBeEnabled();
  await shot(page, info, 'mcp-consent-write-picked');
  await page.getByTestId('connect-allow').click();
  await page.waitForURL('https://client.example.com/**');
  const token = await request.post('/oauth/token', {
    form: {
      grant_type: 'authorization_code',
      code: back().searchParams.get('code')!,
      code_verifier: verifier,
      client_id: client,
      redirect_uri: REDIRECT,
      resource: `${baseURL}/mcp`,
    },
  });
  expect(token.status()).toBe(200);
  const access = ((await token.json()) as { access_token: string }).access_token;

  const tools = (await rpc(request, access, 'tools/list')).result!.tools!.map((t) => t.name);
  expect(tools).toHaveLength(13);
  expect(tools).toContain('send_text');
  expect(tools).toContain('send_file');
  const typed = await rpc(request, access, 'tools/call', {
    name: 'send_text',
    arguments: { address: SHELL0, text: 'echo consent$((150+4))typed', enter: true },
  });
  expect(typed.result!.content![0].text).toBe('sent');
  await expect
    .poll(async () => {
      const read = await rpc(request, access, 'tools/call', {
        name: 'read_pane',
        arguments: { address: SHELL0 },
      });
      return read.result!.content![0].text;
    })
    .toContain('consent154typed');
  // The other pane was ticked to read and is no pane to type into.
  const elsewhere = await rpc(request, access, 'tools/call', {
    name: 'send_text',
    arguments: { address: `${HOST}/work/0.1`, text: 'echo owned' },
  });
  expect(elsewhere.result!.isError).toBe(true);
});

test('154 a hub that does not let the door write shows no list to type into', async ({
  page,
  request,
  baseURL,
}, info) => {
  test.skip(!CONNECT, 'needs the hub with --mcp');
  // The hub of this spec lets the door write; what the page does for one
  // that does not is seen by answering its question as such a hub would.
  await page.route('**/oauth/pending?*', async (route) => {
    const res = await route.fetch();
    const body = (await res.json()) as Record<string, unknown>;
    await route.fulfill({ response: res, json: { ...body, write: [], may_write: false } });
  });
  const client = await register(request, 'example-assistant');
  await ask(page, baseURL!, client);
  await page.getByTestId('provider-oidc').click();
  await expect(page.getByTestId('connect-pattern')).toHaveCount(2);
  await expect(page.getByTestId('connect-write')).toHaveCount(0);
  await expect(page.getByTestId('connect-write-warn')).toHaveCount(0);
  await expect(page.getByTestId('connect')).toContainText('It can read and never type.');
  await expect(page.getByTestId('connect')).toContainText('The token lasts a year');
  await shot(page, info, 'mcp-consent-read-only');
});
