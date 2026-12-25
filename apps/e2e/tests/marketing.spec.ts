import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { expect, test } from '@playwright/test';
import { repoRoot } from '../helpers/runtime';

const marketingUrl = pathToFileURL(path.join(repoRoot, 'marketing.html')).href;

test.describe('marketing page', () => {
  test('publishes SEO metadata and optimized media', async ({ page }) => {
    await page.goto(marketingUrl);
    await expect(page.locator('meta[name="description"]')).toHaveAttribute('content', /DecisionForge/);
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute(
      'href',
      'https://romankreisel.github.io/decision-forge/',
    );
    await expect(page.locator('meta[property="og:title"]')).toHaveAttribute('content', /DecisionForge/);
    await expect(page.locator('meta[name="twitter:card"]')).toHaveAttribute('content', 'summary_large_image');
    const jsonLd = await page.locator('script[type="application/ld+json"]').textContent();
    expect(JSON.parse(jsonLd ?? '{}')).toMatchObject({
      '@type': 'SoftwareApplication',
      name: 'DecisionForge',
    });

    for (const image of await page.locator('main img').all()) {
      await expect(image).toHaveAttribute('width', /^\d+$/);
      await expect(image).toHaveAttribute('height', /^\d+$/);
    }
    expect(await page.locator('source[type="image/webp"]').count()).toBeGreaterThanOrEqual(4);
    await expect(page.locator('.video-embed iframe')).toHaveCount(0);
    await expect(page.locator('a.video-facade')).toHaveAttribute('href', /youtube/);
  });

  test('video facade loads the privacy-friendly player on click', async ({ page }) => {
    await page.route('https://www.youtube-nocookie.com/**', route =>
      route.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>stub</title>' }),
    );
    await page.goto(marketingUrl);
    await page.locator('a.video-facade').click();
    const iframe = page.locator('.video-embed iframe');
    await expect(iframe).toHaveCount(1);
    await expect(iframe).toHaveAttribute(
      'src',
      'https://www.youtube-nocookie.com/embed/n3R9uOvf2kI?autoplay=1',
    );
  });
});
