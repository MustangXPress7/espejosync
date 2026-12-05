---
description: "Test web apps with Playwright — navigate, click, fill, screenshot, console logs"
argumentHint: "<url> [--script <path>] [--headed]"
---

# /webtest

Interactive web app testing using the **WebApp Testing** skill (Playwright). Navigate, interact, capture screenshots, view console logs, and verify frontend behavior.

## Usage

```
/webtest https://localhost:3000
/webtest https://app.example.com --script ./tests/login.test.ts
/webtest https://staging.example.com --headed --screenshot ./bug.png
```

## Options

| Option | Description |
|--------|-------------|
| `--script <path>` | Playwright test file to run |
| `--headed` | Show browser UI (default: headless) |
| `--screenshot <path>` | Save screenshot on failure or at end |
| `--video <dir>` | Record video of session |
| `--trace <path>` | Save Playwright trace (.zip) |
| `--browser chromium|firefox|webkit` | Browser engine (default: chromium) |
| `--viewport <WxH>` | Viewport size (default: 1280x720) |

## Quick Actions (Interactive Mode)

When run without `--script`, enters interactive REPL:

```
> goto https://example.com
> click "button#submit"
> fill "input[name=email]" "test@example.com"
> screenshot "login.png"
> console
> evaluate "document.title"
> waitForSelector ".toast.success"
```

## Examples

```bash
# Interactive exploration
/webtest https://localhost:5173 --headed

# Run test suite
/webtest https://app.example.com --script ./e2e/critical-path.test.ts --trace ./trace.zip

# Debug flaky test with video
/webtest https://staging.example.com --script ./tests/flaky.test.ts --video ./videos --headed

# Quick screenshot for visual regression
/webtest https://prod.example.com --screenshot ./baseline/homepage.png
```

## Test Script Example

```typescript
// tests/login.test.ts
import { test, expect } from '@playwright/test';

test('user can login', async ({ page }) => {
  await page.goto('/login');
  await page.fill('[name=email]', 'user@example.com');
  await page.fill('[name=password]', 'secret');
  await page.click('button[type=submit]');
  await expect(page.locator('.dashboard')).toBeVisible();
});
```

## Notes

- Requires Playwright installed (`npx playwright install`)
- Console logs captured automatically (errors, warnings, logs)
- Traces open in `npx playwright show-trace trace.zip`
- Exit code reflects test pass/fail