import { expect, type Page, test } from "@playwright/test";

const now = "2027-01-01T12:00:00Z";

async function installExternalPlaybackApi(page: Page) {
  let settings = {
    defaultDurationSeconds: 21600,
    protocol: "http" as "http" | "https",
    httpsAvailable: true,
  };
  const links = [
    {
      fileId: "11111111-1111-4111-8111-111111111111",
      name: "movie.mkv",
      url: "http://192.168.1.80:18787/s/a2b3c4/movie.mkv",
      protocol: "http" as "http" | "https",
      code: "a2b3c4",
      createdAt: now,
      expiresAt: new Date(Date.now() + 6 * 60 * 60 * 1000).toISOString(),
      unlimited: false,
    },
    {
      fileId: "22222222-2222-4222-8222-222222222222",
      name: "anime.mp4",
      url: "http://192.168.1.80:18787/s/x7y8z9/anime.mp4",
      protocol: "http" as "http" | "https",
      code: "x7y8z9",
      createdAt: now,
      unlimited: true,
    },
  ];
  const puts: Array<{ defaultDurationSeconds: number; protocol: string }> = [];
  const extensions: Array<{ durationSeconds?: number; unlimited?: boolean }> = [];
  const posts: Array<{ fileId: string }> = [];
  const videoFile = {
    id: "33333333-3333-4333-8333-333333333333",
    name: "movie-trailer.mp4",
    kind: "file",
    status: "active",
    generation: 1,
    mimeType: "video/mp4",
    size: 1024,
    modTime: now,
    createdAt: now,
    updatedAt: now,
    encryption: false,
  };
  const textFile = {
    id: "44444444-4444-4444-8444-444444444444",
    name: "notes.txt",
    kind: "file",
    status: "active",
    generation: 1,
    mimeType: "text/plain",
    size: 12,
    modTime: now,
    createdAt: now,
    updatedAt: now,
    encryption: false,
  };
  await page.route(
    (url) => url.pathname.startsWith("/api/"),
    async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace(/^\/api/, "");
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
    if (path === "/v1/files" && method === "GET") {
      return route.fulfill({ json: { items: [videoFile, textFile] } });
    }
    if (path === "/v1/files/statistics/drive" && method === "GET") {
      return route.fulfill({
        json: {
          totalFiles: 2,
          totalFolders: 0,
          totalBytes: videoFile.size + textFile.size,
          trashedFiles: 0,
          activeShares: 0,
          openUploads: 0,
        },
      });
    }
    if (path === `/v1/files/${videoFile.id}/content/${videoFile.name}` && method === "GET") {
      return route.fulfill({
        status: 206,
        headers: {
          "Content-Type": "video/mp4",
          "Accept-Ranges": "bytes",
          "Content-Range": "bytes 0-1023/1024",
        },
        body: Buffer.alloc(1024),
      });
    }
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
    if (path === "/external-playback/settings") {
      if (method === "GET") return route.fulfill({ json: settings });
      if (method === "PUT") {
        settings = { ...settings, ...request.postDataJSON() };
        puts.push(request.postDataJSON());
        return route.fulfill({ json: settings });
      }
    }
    if (path === "/external-playback/links" && method === "GET") {
      return route.fulfill({ json: { items: links } });
    }
    if (path === "/external-playback/links" && method === "DELETE") {
      const closed = links.length;
      links.length = 0;
      return route.fulfill({ json: { closed } });
    }
    if (path === "/external-playback/links" && method === "POST") {
      posts.push(request.postDataJSON());
      const created = {
        fileId: "33333333-3333-4333-8333-333333333333",
        name: "new.mp4",
        url: "http://192.168.1.80:18787/s/new234/new.mp4",
        protocol: "http",
        code: "new234",
        createdAt: now,
        expiresAt: new Date(Date.now() + settings.defaultDurationSeconds * 1000).toISOString(),
        unlimited: settings.defaultDurationSeconds < 0,
      };
      links.push(created);
      return route.fulfill({ status: 201, json: created });
    }
    const extendMatch = path.match(/^\/external-playback\/links\/([^/]+)\/extend$/);
    if (extendMatch && method === "POST") {
      const body = request.postDataJSON() as { durationSeconds?: number; unlimited?: boolean };
      extensions.push(body);
      const link = links.find((entry) => entry.fileId === extendMatch[1]);
      if (link) {
        if (body.unlimited) {
          link.unlimited = true;
          delete (link as { expiresAt?: string }).expiresAt;
        } else if (link.expiresAt) {
          link.expiresAt = new Date(
            Date.parse(link.expiresAt) + (body.durationSeconds ?? 0) * 1000,
          ).toISOString();
        }
      }
      return route.fulfill({ json: link });
    }
    const deleteMatch = path.match(/^\/external-playback\/links\/([^/]+)$/);
    if (deleteMatch && method === "DELETE") {
      const index = links.findIndex((entry) => entry.fileId === deleteMatch[1]);
      if (index >= 0) links.splice(index, 1);
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({
      status: 404,
      json: { error: { code: "not_found", message: `${method} ${path}` } },
    });
    },
  );
  return { settings: () => settings, puts, extensions, posts, links };
}

test("sidebar external playback lists links and supports copy, QR, extend and end", async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, "desktop sidebar layout");
  const state = await installExternalPlaybackApi(page);
  await page.goto("/external-playback");
  await expect(page.getByRole("heading", { name: "External playback", level: 1 })).toBeVisible();
  const nav = page.locator("aside nav").first();
  const labels = await nav.getByRole("link").allTextContents();
  expect(labels.map((label) => label.trim())).toEqual([
    "Files",
    "Shared",
    "Shared with me",
    "External playback",
    "Storage",
    "Tasks",
    "Trash",
  ]);
  await page.getByRole("link", { name: "External playback" }).click();
  await expect(page).toHaveURL(/\/external-playback$/);
  await expect(page.getByRole("heading", { name: "External playback" })).toBeVisible();
  await expect(page.getByText("movie.mkv", { exact: true })).toBeVisible();
  await expect(page.getByText("anime.mp4", { exact: true })).toBeVisible();
  await expect(page.getByText("No automatic expiry")).toBeVisible();
  await expect(page.getByText(/remaining/).first()).toBeVisible();

  await page.getByRole("button", { name: "Copy link" }).first().click();
  await expect(page.getByText("External playback link copied")).toBeVisible();

  await page.getByRole("button", { name: "QR code" }).first().click();
  const qrDialog = page.getByRole("dialog");
  await expect(qrDialog.getByText("Scan this code or paste the link into an external player.")).toBeVisible();
  await expect(qrDialog.locator("svg").first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await page.getByRole("button", { name: "Extend", exact: true }).click();
  const extendDialog = page.getByRole("dialog");
  await expect(extendDialog.getByText("Extend by a custom amount")).toBeVisible();
  await extendDialog.getByRole("button", { name: "+30 minutes" }).click();
  await expect(page.getByText("External playback extended")).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(state.extensions.at(-1)).toEqual({ durationSeconds: 1800 });

  await page.getByRole("button", { name: "End", exact: true }).first().click();
  const confirm = page.getByRole("alertdialog");
  await expect(confirm.getByText("End external playback?")).toBeVisible();
  await confirm.getByRole("button", { name: "End", exact: true }).click();
  await expect(page.getByText("movie.mkv", { exact: true })).toHaveCount(0);
  await expect(page.getByText("anime.mp4", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "End", exact: true }).click();
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: "End", exact: true })
    .click();
  await expect(page.getByText("No external playback links")).toBeVisible();
});

test("external playback settings save presets, unlimited, custom duration and protocol", async ({
  page,
}) => {
  const state = await installExternalPlaybackApi(page);
  await page.goto("/settings/external-playback");
  await expect(page.getByRole("heading", { name: "External playback", level: 1 })).toBeVisible();
  const defaultDuration = page.getByRole("button", { name: /Default duration/ });
  await expect(defaultDuration).toContainText("6 hours");

  await defaultDuration.click();
  await page.getByRole("option", { name: "Unlimited" }).click();
  await expect
    .poll(() => state.settings().defaultDurationSeconds)
    .toBe(-1);
  await expect(
    page.getByText("Links without an expiry can still be ended at any time from External playback."),
  ).toBeVisible();

  await page.getByRole("button", { name: /Default duration/ }).click();
  await page.getByRole("option", { name: "Custom…" }).click();
  const valueInput = page.getByRole("textbox", { name: "Duration value" });
  await valueInput.fill("2");
  await page.getByRole("button", { name: /Duration unit/ }).click();
  await page.getByRole("option", { name: "days" }).click();
  await page.getByRole("button", { name: "Apply" }).click();
  await expect
    .poll(() => state.settings().defaultDurationSeconds)
    .toBe(2 * 24 * 60 * 60);

  await page.getByRole("button", { name: /Link protocol/ }).click();
  await page.getByRole("option", { name: "HTTPS" }).click();
  await expect.poll(() => state.settings().protocol).toBe("https");
  expect(state.puts.at(-1)).toMatchObject({ protocol: "https", defaultDurationSeconds: 172800 });
});

test("video preview creates and copies an external playback link", async ({ page, isMobile }) => {
  test.skip(isMobile, "desktop file list opens rows with Enter");
  const state = await installExternalPlaybackApi(page);
  await page.goto("/files");
  const row = page.getByRole("row", { name: /movie-trailer\.mp4/ });
  await expect(row).toBeVisible();
  await row.focus();
  await page.keyboard.press("Enter");
  const externalButton = page.getByRole("button", { name: "External playback" });
  await expect(externalButton).toBeVisible();
  await externalButton.click();
  await expect(page.getByText("External playback link copied")).toBeVisible();
  expect(state.posts).toEqual([{ fileId: "33333333-3333-4333-8333-333333333333" }]);
});

test("selected media file creates a link and offers its QR code from the toast", async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, "desktop file list selection");
  const state = await installExternalPlaybackApi(page);
  await page.goto("/files");
  const videoRow = page.getByRole("row", { name: /movie-trailer\.mp4/ });
  const textRow = page.getByRole("row", { name: /notes\.txt/ });

  await textRow.click();
  await expect(page.getByRole("button", { name: "External playback" })).toHaveCount(0);
  await videoRow.click();
  const externalButton = page.getByRole("button", { name: "External playback" });
  await expect(externalButton).toBeVisible();
  await externalButton.click();

  const toast = page.locator("[data-sonner-toast]").filter({
    hasText: "External playback link copied",
  });
  await expect(toast).toBeVisible();
  expect(state.posts).toEqual([{ fileId: "33333333-3333-4333-8333-333333333333" }]);
  await toast.getByRole("button", { name: "QR code" }).click();

  await expect(page).toHaveURL(/\/external-playback\?qr=/);
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("http://192.168.1.80:18787/s/new234/new.mp4");
});

test("desktop right-click on a media file offers external playback", async ({
  page,
  isMobile,
}) => {
  test.skip(isMobile, "desktop right-click menu");
  const state = await installExternalPlaybackApi(page);
  await page.goto("/files");
  const videoRow = page.getByRole("row", { name: /movie-trailer\.mp4/ });
  const textRow = page.getByRole("row", { name: /notes\.txt/ });

  await textRow.click({ button: "right" });
  await expect(page.getByRole("menu", { name: "File actions" })).toHaveCount(0);
  await videoRow.click({ button: "right" });
  const item = page.getByRole("menuitem", { name: "External playback" });
  await expect(item).toBeVisible();
  await item.click();

  await expect(page.getByText("External playback link copied")).toBeVisible();
  expect(state.posts).toEqual([{ fileId: "33333333-3333-4333-8333-333333333333" }]);
  await expect(page.getByRole("menu", { name: "File actions" })).toHaveCount(0);
});
