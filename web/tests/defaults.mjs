import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const baseURL = process.env.TAKT_URL;
assert(
  baseURL &&
    new URL(baseURL).hostname === "127.0.0.1" &&
    process.env.PLATFORM_ADMIN_KEY,
);
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await browser.newContext({
  baseURL,
  viewport: { width: 1366, height: 850 },
});
const p = await ctx.newPage();
p.setDefaultTimeout(4500);
const errors = [];
p.on("pageerror", (err) => errors.push(err.message));
const button = (name) => p.getByRole("button", { name, exact: true });
const field = (label) => p.getByLabel(label, { exact: true });
const read = async () =>
  (await ctx.request.get("/api/platform/defaults")).json();
const write = async (data) => {
  const r = await ctx.request.put("/api/platform/defaults", { data });
  assert.equal(r.status(), 200);
  return r.json();
};
const open = async () => {
  await button("Изменить тариф и подарок").click();
  await field("За бронь, ₽").waitFor();
};
const fee = "За бронь, ₽",
  gift = "Приветственный подарок, ₽",
  save = "Сохранить изменения";
let before;
try {
  await ctx.request.post("/api/platform/login", {
    data: { key: process.env.PLATFORM_ADMIN_KEY },
  });
  before = await read();
  await p.goto("/platform");
  await open();
  assert.equal(await field(fee).inputValue(), "20");
  assert.equal(await field(gift).inputValue(), "100");
  assert(await button(save).isDisabled());
  await p.screenshot({ path: "../.local/qa/defaults.png" });
  await field(fee).fill("-3");
  assert(await button(save).isDisabled());
  await field(fee).fill("12.34");
  await field(gift).fill("0");
  await p.getByText("Новые студии не получат подарок.").waitFor();
  await field(gift).fill("54.32");
  await field("База за месяц, ₽").fill("950");
  await button("За день").click();
  await field("Зал за день, ₽").fill("8.50");
  await field("База за день, ₽").fill("5.01");
  await button(save).click();
  await p.getByText("Тариф и подарок для новых студий сохранены.").waitFor();
  const saved = await read();
  assert.deepEqual(saved, {
    ...before,
    version: before.version + 1,
    mode: "daily",
    perBooking: 1234,
    gift: 5432,
    monthlyBase: 95000,
    dailyPerRoom: 850,
    dailyBase: 501,
  });
  await p.setViewportSize({ width: 390, height: 844 });
  await p.reload();
  await open();
  assert.equal(await field(fee).inputValue(), "12.34");
  assert.equal(await field(gift).inputValue(), "54.32");
  assert.equal(await field("Зал за день, ₽").inputValue(), "8.5");
  await p.screenshot({ path: "../.local/qa/defaults-mobile.png" });
  assert(
    await p
      .locator("dialog[open]")
      .evaluate(
        (d) =>
          d.scrollWidth <= d.clientWidth &&
          document.documentElement.scrollWidth <= innerWidth,
      ),
  );
  await button("За месяц").click();
  assert.equal(await field("База за месяц, ₽").inputValue(), "950");
  await button("Отмена").click();
  assert.deepEqual(await read(), saved);
  await open();
  await write({ ...saved, gift: 3333 });
  await field(gift).fill("45");
  await button(save).click();
  await button("Загрузить настройки").click();
  await p.waitForFunction(
    () => document.querySelector(".present input")?.value === "33.33",
  );
  assert(await button(save).isDisabled());
  assert.deepEqual(errors, []);
  console.log(
    "Defaults: monthly and daily, kopecks, zero gift, mobile, cancel, reload and conflicting edits OK",
  );
} catch (e) {
  await p.screenshot({ path: "../.local/qa/defaults-error.png" });
  console.log(errors, (await p.locator("body").innerText()).slice(-800));
  throw e;
} finally {
  try {
    if (before?.version)
      await write({ ...before, version: (await read()).version });
  } finally {
    await browser.close();
  }
}
