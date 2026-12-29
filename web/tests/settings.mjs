import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const base = process.env.TAKT_URL;
assert(base && new URL(base).hostname === "127.0.0.1");
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const admin = await browser.newContext({
  viewport: { width: 1366, height: 850 },
});
const visitor = await browser.newContext({
  viewport: { width: 390, height: 844 },
});
const p = await admin.newPage(),
  c = await visitor.newPage();
const errors = [];
for (const page of [p, c]) {
  page.setDefaultTimeout(5000);
  page.on("pageerror", (err) => errors.push(err.message));
}
const api = async (path, data) => {
  const res = await admin.request.post(base + "/api/" + path, { data });
  assert.equal(res.status(), 200, path);
  return res.json();
};
const btn = (page, name) => page.getByRole("button", { name, exact: true });
const shot = (page, name) =>
  page.screenshot({ path: "../.local/qa/" + name + ".png" });
const field = (label) => p.getByLabel(label, { exact: true });
const width = async (page) =>
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
try {
  const owner = "+79" + String(Date.now()).slice(-9);
  await api("login", { phone: owner, code: "0000" });
  const { id } = await api("businesses", { name: "Студия 1" });
  const root = "businesses/" + id;
  await p.goto(base);
  await btn(p, "Настройки бизнеса").click();
  await field("Название студии").waitFor();
  const url = await p
    .getByRole("link", { name: "Открыть страницу записи" })
    .getAttribute("href");
  assert.equal(url, base + "/b/" + id);
  await c.goto(url);
  await c.locator(".live.online").waitFor();
  assert.equal(await c.locator(".studio-contacts").count(), 0);
  const name = "Ритм",
    address = "Москва, ул. Садовая, 12, 3-й этаж",
    phone = "+7 999 123-45-67";
  await field("Название студии").fill(name);
  await field("Адрес").fill(address);
  await field("Контактный телефон").fill("123");
  const save = btn(p, "Сохранить изменения");
  assert.equal(await save.isEnabled(), false);
  await field("Контактный телефон").fill(phone);
  await p.locator(".preview").getByText(address).waitFor();
  await shot(p, "settings");
  await save.click();
  await c.getByRole("heading", { name, exact: true }).waitFor();
  await c.getByText(address, { exact: true }).waitFor();
  assert.equal(
    await c.getByRole("link", { name: phone }).getAttribute("href"),
    "tel:+79991234567",
  );
  assert.equal(await c.locator("input[type=tel]").count(), 0);
  assert.equal(c.url(), url);
  await btn(p, name).click();
  await p.locator(".dialog").getByText(name, { exact: true }).waitFor();
  await btn(p, "Закрыть").click();
  await p.reload();
  await field("Контактный телефон").waitFor();
  assert.equal(await field("Контактный телефон").inputValue(), phone);
  assert.equal(await field("Адрес").inputValue(), address);
  console.log(
    "Settings: no rooms, preview, live public contacts, tel link, workspace, persistence OK",
  );
  await api(root + "/rooms", {
    name: "Большой зал",
    area: 40,
    rate: 900,
    color: 0,
    week: Array(7).fill({ start: 0, end: 1440 }),
    rules: [],
  });
  await c.getByRole("heading", { name: "Большой зал" }).waitFor();
  await btn(c, "Вперёд").click();
  await c.locator(".choice").first().waitFor();
  await width(c);
  await shot(c, "contacts");
  await c.setViewportSize({ width: 1366, height: 850 });
  await shot(c, "contacts-wide");
  await p.setViewportSize({ width: 390, height: 844 });
  await width(p);
  await shot(p, "settings-mobile");
  const stale = await admin.newPage();
  await stale.goto(base + "/#settings");
  await stale.getByLabel("Адрес", { exact: true }).fill("Не перезаписывать");
  await field("Адрес").fill("");
  await field("Контактный телефон").fill("");
  await save.click();
  await c.locator(".studio-contacts").waitFor({ state: "detached" });
  await btn(stale, "Загрузить актуальные данные").waitFor({ timeout: 5000 });
  assert.equal(
    await stale.getByLabel("Адрес", { exact: true }).inputValue(),
    "Не перезаписывать",
  );
  await btn(stale, "Загрузить актуальные данные").click();
  assert.equal(
    await stale.getByLabel("Адрес", { exact: true }).inputValue(),
    "",
  );
  assert.equal((await visitor.cookies()).length, 0);
  assert.deepEqual(errors, []);
  console.log(
    "Settings: mobile and desktop, cleared contacts, concurrent edits, anonymous access OK",
  );
} finally {
  await browser.close();
}
