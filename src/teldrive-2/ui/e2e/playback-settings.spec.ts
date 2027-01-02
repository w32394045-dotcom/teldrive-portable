import { expect, type Page, test } from "@playwright/test";

const MIB = 1024 * 1024;
const GIB = 1024 * MIB;
const now = "2027-01-02T12:00:00Z";

async function installPlaybackSettingsApi(page: Page) {
  let settings = {
    bufferBytes: 128 * MIB,
    minBufferBytes: 1 * MIB,
    maxBufferBytes: 4 * GIB,
    chunkBytes: 1 * MIB,
  };
  const puts: Array<{ bufferBytes: number }> = [];
  await page.route(
    (url) => url.pathname.startsWith("/api/"),
    async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname.replace(/^\/api/, "");
      const method = request.method();
      if (path === "/v1/me" && method === "GET") {
        return route.fulfill({
          json: {
            userId: 1,
            displayName: "Fixture User",
            username: "fixture",
            premium: true,
            role: "owner",
            capabilities: ["files.read", "files.write", "system.manageUsers", "system.manageJobs"],
            createdAt: now,
          },
        });
      }
      if (path === "/v1/jobs" && method === "GET") return route.fulfill({ json: { tasks: [] } });
      if (path === "/system/status" && method === "GET") {
        return route.fulfill({
          json: {
            address: "0.0.0.0:18787",
            url: "http://127.0.0.1:18787/",
            networkEnabled: true,
            boundToNetwork: true,
            pendingDevices: 0,
            desktop: false,
          },
        });
      }
      if (path === "/playback/settings") {
        if (method === "GET") return route.fulfill({ json: settings });
        if (method === "PUT") {
          const body = request.postDataJSON() as { bufferBytes: number };
          puts.push(body);
          settings = {
            ...settings,
            bufferBytes: Math.ceil(body.bufferBytes / settings.chunkBytes) * settings.chunkBytes,
          };
          return route.fulfill({ json: settings });
        }
      }
      return route.fulfill({
        status: 404,
        json: { error: { code: "not_found", message: `${method} ${path}` } },
      });
    },
  );
  return { settings: () => settings, puts };
}

test("playback settings save presets and custom buffer sizes from MiB to GiB", async ({ page }) => {
  const state = await installPlaybackSettingsApi(page);
  await page.goto("/settings/playback");
  await expect(page.getByRole("heading", { name: "Playback", level: 1 })).toBeVisible();

  const bufferSize = page.getByRole("button", { name: /Buffer size/ });
  await expect(bufferSize).toContainText("128 MiB");
  await bufferSize.click();
  await page.getByRole("option", { name: "256 MiB" }).click();
  await expect.poll(() => state.settings().bufferBytes).toBe(256 * MIB);
  await expect(page.getByRole("button", { name: /Buffer size/ })).toContainText("256 MiB");

  await page.getByRole("button", { name: /Buffer size/ }).click();
  await page.getByRole("option", { name: "Custom…" }).click();
  const valueInput = page.getByRole("textbox", { name: "Custom buffer size" });
  await expect(valueInput).toHaveValue("256");
  await valueInput.fill("64");
  await page.getByRole("button", { name: "Apply" }).click();
  await expect.poll(() => state.settings().bufferBytes).toBe(64 * MIB);
  expect(state.puts.at(-1)).toEqual({ bufferBytes: 64 * MIB });

  await page.getByRole("button", { name: /Buffer unit/ }).click();
  await page.getByRole("option", { name: "KiB", exact: true }).click();
  await valueInput.fill("1536");
  await page.getByRole("button", { name: "Apply" }).click();
  await expect.poll(() => state.settings().bufferBytes).toBe(2 * MIB);
  expect(state.puts.at(-1)).toEqual({ bufferBytes: 2 * MIB });
  await expect(valueInput).toHaveValue("2");
  await expect(page.getByRole("button", { name: /Buffer unit/ })).toContainText("MiB");

  await page.getByRole("button", { name: /Buffer unit/ }).click();
  await page.getByRole("option", { name: "GiB", exact: true }).click();
  await expect(valueInput).toHaveValue("1");
  await page.getByRole("button", { name: "Apply" }).click();
  await expect.poll(() => state.settings().bufferBytes).toBe(GIB);
  expect(state.puts.at(-1)).toEqual({ bufferBytes: GIB });
  await expect(page.getByRole("button", { name: /Buffer size/ })).toContainText("1 GiB");
});
