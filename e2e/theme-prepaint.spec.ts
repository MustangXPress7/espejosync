import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { unlockGate } from './helpers';

const THEME_KEY = 'espejosync.theme';
const LANG_KEY = 'espejosync.lang';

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

  test('DB language divergence does not override local device language (D-25.5-16)', async ({ browser }) => {
    // Set DB ui_language to en via real settings API (operator session).
    const adminContext = await freshContext(browser);
    const adminPage = await adminContext.newPage();
    await unlockGate(adminPage);
    const setResp = await adminPage.request.post('/api/settings/language', {
      data: { language: 'en' },
    });
    expect(setResp.ok()).toBeTruthy();
    await adminContext.close();

    // Fresh device: local lang is es, DB is en -> UI must stay Spanish.
    const gateContext = await freshContext(browser);
    await gateContext.addInitScript((key) => {
      try { localStorage.setItem(key, 'es'); } catch { /* ignore */ }
    }, LANG_KEY);
    const gatePage = await gateContext.newPage();
    await gatePage.goto('/gate');
    await expect(gatePage.locator('html')).toHaveAttribute('lang', 'es');
    await expect(gatePage.getByRole('button', { name: 'Desbloquear' })).toBeVisible();
    await gateContext.close();

    // App page: same divergence, local es must win.
    const appContext = await freshContext(browser);
    await appContext.addInitScript((key) => {
      try { localStorage.setItem(key, 'es'); } catch { /* ignore */ }
    }, LANG_KEY);
    const appPage = await appContext.newPage();
    const langRequests: string[] = [];
    await appPage.route('**/api/settings/language', async (route) => {
      langRequests.push(route.request().method());
      await route.continue();
    });
    await unlockGate(appPage);
    await expect(appPage.locator('html')).toHaveAttribute('lang', 'es');

    // Change language via Persona account window: local-only, immediate, no server call.
    await appPage.locator('[data-action="act_0"]').click();
    const dialog = appPage.locator('#mobile-user-menu');
    await expect(dialog).toBeVisible();
    const langSelect = appPage.locator('#ui-language-select');
    await expect(langSelect).toBeVisible();
    await langSelect.selectOption('en');

    await expect(appPage.locator('html')).toHaveAttribute('lang', 'en');
    const storedLang = await appPage.evaluate((key) => localStorage.getItem(key), LANG_KEY);
    expect(storedLang).toBe('en');
    expect(langRequests).toEqual([]);
    await appContext.close();
  });
});
