import { expect, test } from "@playwright/test";
import { ALL_ROUTES } from "../src/lib/nav";

// The API is usually not running during smoke tests: every page must still render
// and show an honest offline / capability state rather than crash or show fake data.
for (const route of ALL_ROUTES) {
  test(`renders ${route}`, async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const res = await page.goto(route);
    expect(res?.status(), `HTTP status for ${route}`).toBeLessThan(400);
    await expect(page.locator("main h1").first()).toBeVisible();
    await expect(page.getByRole("navigation").first()).toBeAttached();
    expect(errors, `uncaught errors on ${route}`).toEqual([]);
  });
}

test("unknown routes show the 404 page", async ({ page }) => {
  const res = await page.goto("/definitely-not-a-route");
  expect(res?.status()).toBe(404);
  await expect(page.getByText("No route to host")).toBeVisible();
});
