import { expect, test } from '@playwright/test';
import { control, HOST, shot, signIn } from './fixtures';

// No harness has a hook for a turn that starts again without its owner.
// The ending its last Stop reported would stand for as long as the new
// turn ran; now the agent's watcher sees the turn on the screen and takes
// the ending back, with nothing typed and no hook speaking again.
test.skip(!process.env.MX_AGENTS, 'needs the agents environment');

const BUSY = `${HOST}/work/0.1`;

test('137 an ending the hooks left behind is taken back when the turn runs on', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  const row = page.getByTestId('pane-row').filter({ hasText: BUSY });
  const pane = await control(request, '/pane-id', { target: 'work:0.1' });
  // A harness drawing a turn that is running: an input prompt, and under
  // it the way out of the turn, redrawn every second.
  await control(request, '/fake-harness', { target: 'work:0.1', name: 'claude', busy: '1' });
  await expect(row).toHaveAttribute('data-state', 'working', { timeout: 15_000 });
  // Its hooks say the turn ended, as a Stop hook does.
  await control(request, '/notify', { pane, kind: 'done', text: '' });
  await expect(row.getByTestId('badge')).toHaveAttribute('data-kind', 'done', { timeout: 10_000 });
  await expect(row).toHaveAttribute('data-state', 'waiting');
  await shot(page, info, '137-the-ending-left-behind');
  // Nothing is typed here or on the host, and no hook speaks again: the
  // turn is still running on the screen, so the ending goes on its own.
  await expect(row.getByTestId('badge')).toHaveCount(0, { timeout: 25_000 });
  await expect(row).toHaveAttribute('data-state', 'working');
  await shot(page, info, '137-taken-back');
  // The stand-in goes, by its own interrupt or with its pane.
  await control(request, '/key', { target: 'work:0.1', key: 'C-c' });
  await expect
    .poll(
      async () =>
        (await row.count()) === 0 ||
        (await row.getByTestId('pane-title').getAttribute('data-agent')) !== 'claude',
      { timeout: 15_000 },
    )
    .toBe(true);
});
