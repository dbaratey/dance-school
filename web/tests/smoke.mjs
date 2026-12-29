import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const base = process.env.TAKT_URL || "http://127.0.0.1:8087";
const phone = "+79" + String(Date.now()).slice(-9);
const errors = [];
async function setup(context) {
  const page = await context.newPage();
  page.setDefaultTimeout(4000);
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.status() >= 400) console.error(r.status(), r.url());
  });
  return page;
}
const click = (p, s) =>
  p.getByRole("button", { name: s, exact: true }).first().click();
const fill = (p, s, value) => p.getByLabel(s, { exact: true }).fill(value);
async function login(p, phone) {
  await fill(p, "Телефон", phone);
  await click(p, "Продолжить");
  await p.locator("[inputmode=numeric]").fill("0000");
  await p.getByRole("button", { name: "Войти", exact: true }).last().click();
}
const admin = await browser.newContext();
const p = await setup(admin);
const client = await browser.newContext({
  viewport: { width: 390, height: 844 },
});
const c = await setup(client);
try {
  await p.addInitScript(() => (localStorage.takt_seen = "yes"));
  await p.goto(base);
  await login(p, phone);
  await fill(p, "Название", "Студия 1");
  await click(p, "Создать бизнес");
  await p.locator(".dialog input").first().fill("Малый зал");
  await click(p, "Сохранить");
  await p.locator(".hall-name").first().waitFor();
  await click(p, "Залы");
  await click(p, "Добавить зал");
  await fill(p, "Название", "Большой зал");
  await click(p, "Сохранить");
  await click(p, "Тарифы");
  await click(p, "Настроить тарифы");
  await click(p, "Добавить правило");
  await fill(p, "Цена, ₽/ч", "1250");
  await click(p, "Сохранить");
  await p.locator(".dialog").waitFor({ state: "detached" });
  await click(p, "Календарь");
  await click(p, "Вперёд");
  await click(p, "Неделя");
  await p.locator(".track").nth(6).waitFor();
  await click(p, "День");
  await p.locator(".slot:enabled").first().click();
  await fill(p, "Имя клиента", "Алексей Петров");
  await fill(p, "Телефон клиента", phone.replace("+79", "+70"));
  await click(p, "Забронировать");
  await p.locator(".event").first().click();
  await click(p, "Перенести бронь");
  await p.locator(".dialog select").first().selectOption({ index: 1 });
  await p.waitForTimeout(150);
  await click(p, "Перенести");
  await p.locator(".track").nth(1).locator(".event").waitFor();
  console.log(
    "admin setup, second room, pricing, calendar, create and move OK",
  );
  await click(p, "Интеграции");
  await click(p, "Входящие");
  await p
    .locator("section.scroll form select")
    .first()
    .selectOption({ index: 1 });
  await click(p, "Отправить");
  await p.getByText("Входящее событие обработано").waitFor();
  await click(p, "Календарь");
  await p.locator(".event").first().click();
  await p.locator(".dialog").getByText("Оплачено", { exact: true }).waitFor();
  await click(p, "Отменить бронь");
  await click(p, "Да, отменить");
  await p.locator(".event").waitFor({ state: "detached" });
  const href = await p
    .locator('a[title="Страница записи"]')
    .getAttribute("href");
  console.log("integration, payment and admin cancel OK");
  const loginRequests = [];
  c.on("request", (req) => {
    if (new URL(req.url()).pathname === "/api/login")
      loginRequests.push(req.method());
  });
  await c.goto(href);
  await c.locator(".intro").waitFor();
  assert.equal(await c.locator(".dialog, .login").count(), 0);
  assert.equal(
    await c.getByRole("button", { name: "Войти", exact: true }).count(),
    0,
  );
  assert.equal(await c.locator(".brand").getAttribute("href"), href);
  await click(c, "Вперёд");
  await c.waitForTimeout(200);
  assert.match(await c.locator(".choice small").first().innerText(), /1\s250/);
  await click(c, "08:00");
  assert.deepEqual(loginRequests, []);
  assert.equal((await client.cookies()).length, 0);
  await fill(c, "Ваше имя", "Мария");
  await fill(c, "Телефон для связи", phone.replace("+79", "+70"));
  await c.screenshot({ path: "../.local/qa/guest-form.png" });
  await click(c, "Забронировать");
  await c.getByText("Зал забронирован").waitFor();
  assert.deepEqual(loginRequests, []);
  assert.equal((await client.cookies()).length, 0);
  await p.locator(".event").getByText("Мария").waitFor();
  await c.screenshot({ path: "../.local/qa/guest-success.png" });
  await click(c, "Готово");
  await c.getByRole("link", { name: "Мои брони", exact: true }).click();
  await c.getByText("Вход и регистрация").waitFor();
  await login(c, phone.replace("+79", "+70"));
  await c.getByText("Студия 1 · Малый зал").waitFor();
  await c.close();
  const other = await setup(client);
  await other.goto(base + "/mine");
  await other.getByText("Студия 1 · Малый зал").waitFor();
  await click(other, "Отменить");
  await click(other, "Да, отменить");
  await other.locator(".dialog").waitFor({ state: "detached" });
  await other.goto(href);
  await click(other, "Вперёд");
  await other.waitForTimeout(200);
  await other.getByRole("button", { name: "08:00" }).first().waitFor();
  const endpoint = base + "/api/businesses/" + href.split("/").pop();
  for (let n = 3; n <= 30; n++) {
    const res = await admin.request.post(endpoint + "/rooms", {
      data: {
        name: "Зал " + n,
        color: n % 8,
        area: 60,
        rate: 1000,
        week: Array(7).fill({ start: 480, end: 1380 }),
        rules: [],
      },
    });
    assert.equal(res.status(), 200);
  }
  await p.reload();
  await p.locator(".track").nth(29).waitFor();
  await p.getByLabel("Фильтр по залам").selectOption({ label: "Зал 30" });
  assert.equal(await p.locator(".track").count(), 1);
  console.log("30 rooms, calendar and filter OK");
  assert.deepEqual(errors, []);
  console.log(
    "mobile guest booking without login or cookie, live calendar, private cabinet, session, client cancel OK",
  );
} catch (e) {
  console.error(errors);
  for (const [i, t] of [p, c].entries())
    if (!t.isClosed()) {
      console.log((await t.locator("body").innerText()).slice(-850));
      await t.screenshot({ path: "../.local/error" + i + ".png" });
    }
  throw e;
} finally {
  await browser.close();
}
