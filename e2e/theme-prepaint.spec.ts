import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { unlockGate } from './helpers';

const THEME_KEY = 'espejosync.theme';

async function freshContext(browser: import('@playwright/test').Browser): Promise<BrowserContext> {
  return await browser.newContext();
}

async function themeOn(page: Page, url: string): Promise<string | null> {
  await page.goto(url);
  return await page.evaluate(() => document.documentElement.dataset.theme ?? null);
}

test.describe('theme prepaint (D-25.5-16)', () => {
  test('forced dark beats light OS on /gate', async ({ browser }) => {
    const context = await freshContext(browser);
    await context.addInitScript((key) => {
      try { localStorage.setItem(key, 'dark'); } catch { /* ignore */ }
    }, THEME_KEY);
    const page = await context.newPage();
    await page.emulateMedia({ colorScheme: 'light' });
    await page.goto('/gate');
    const theme = await page.evaluate(() => document.documentElement.dataset.theme);
    expect(theme).toBe('dark');
    await context.close();
  });

  test('forced light beats dark OS on /, /gate, /join', async ({ browser }) => {
    // /gate and /join can be checked in a fresh (unauthenticated) context.
    const context = await freshContext(browser);
    await context.addInitScript((key) => {
      try { localStorage.setItem(key, 'light'); } catch { /* ignore */ }
    }, THEME_KEY);
    const page = await context.newPage();
    await page.emulateMedia({ colorScheme: 'dark' });

    await page.goto('/gate');
    expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe('light');

    await page.goto('/join');
    expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe('light');
    await context.close();

    // / (app) requires an authenticated session.
    const appContext = await freshContext(browser);
    await appContext.addInitScript((key) => {
      try { localStorage.setItem(key, 'light'); } catch { /* ignore */ }
    }, THEME_KEY);
    const appPage = await appContext.newPage();
    await appPage.emulateMedia({ colorScheme: 'dark' });
    await unlockGate(appPage);
    // unlockGate leaves us on dashboard (/); confirm theme is still forced light.
    expect(new URL(appPage.url()).pathname).toBe('/');
    expect(await appPage.evaluate(() => document.documentElement.dataset.theme)).toBe('light');
    await appContext.close();
  });

  test('system/absent follows emulated prefers-color-scheme on each page', async ({ browser }) => {
    const context = await freshContext(browser);
    // No stored preference (absent) => system.
    const page = await context.newPage();

    await page.emulateMedia({ colorScheme: 'light' });
    expect(await themeOn(page, '/gate')).toBe('light');
    expect(await themeOn(page, '/join')).toBe('light');

    await page.emulateMedia({ colorScheme: 'dark' });
    expect(await themeOn(page, '/gate')).toBe('dark');
    expect(await themeOn(page, '/join')).toBe('dark');
    await context.close();

    // system stored explicitly behaves the same on app page.
    const appContext = await freshContext(browser);
    await appContext.addInitScript((key) => {
      try { localStorage.setItem(key, 'system'); } catch { /* ignore */ }
    }, THEME_KEY);
    const appPage = await appContext.newPage();
    await appPage.emulateMedia({ colorScheme: 'light' });
    await unlockGate(appPage);
    expect(await appPage.evaluate(() => document.documentElement.dataset.theme)).toBe('light');
    await appContext.close();
  });
});
