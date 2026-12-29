import { chromium } from "playwright-core";
import { strict as assert } from "node:assert";
const base = process.env.TAKT_URL;
const endpoint = process.env.CRM_URL;
if (!base || !endpoint || !process.env.CRM_KEY)
  throw Error(
    "Requires TAKT_URL, CRM_URL and CRM_KEY for an isolated local instance",
  );
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await browser.newContext({
  viewport: { width: 1350, height: 900 },
});
const page = await ctx.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.on("console", (m) => {
  if (m.type() === "error") errors.push(m.text());
});
page.setDefaultTimeout(9500);
const req = ctx.request;
const endpointAPI = base + "/api/";
const phone = "+70" + String(Date.now()).slice(-9);
const post = async (path, data) => {
  const res = await req.post(endpointAPI + path, { data });
  assert.equal(res.status(), 200);
  return await res.json();
};
const btn = (s, root = page) =>
  root.getByRole("button", { name: s, exact: true });
const click = (s, root) => btn(s, root).click();
const text = (s, root = page) => root.getByText(s, { exact: true });
const dialog = page.locator("dialog");
const input = (s) => dialog.getByLabel(s, { exact: true });
const card = (name) =>
  page
    .locator(".destination")
    .filter({ has: page.getByRole("heading", { name, exact: true }) });
const shot = (name) =>
  page.screenshot({ path: "../.local/qa/" + name + ".png" });
const checksize = async () =>
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    true,
  );
const save = async (s = "Сохранить изменения") => {
  await click(s, dialog);
  await dialog.waitFor({ state: "detached" });
};
try {
  await post("login", { phone, code: "0000" });
  const { id } = await post("businesses", { name: "Студия танца" });
  const root = "businesses/" + id;
  await page.goto(base + "/#integration");
  await text("Добавьте первого получателя").waitFor();
  await click("Добавить вебхук", page.locator("header"));
  await input("Название").fill("Отдел продаж");
  await input("URL получателя").fill(endpoint);
  await click("Заголовок", dialog);
  await input("Значение заголовка").fill("Bearer wrong-value");
  await input("Повторы после ошибки").fill("0");
  await input("Первая пауза, сек.").fill("1");
  await shot("form");
  await save("Создать вебхук");
  const main = card("Отдел продаж");
  await click("Отправить тест", main);
  await text("HTTP 401").waitFor();
  await text(
    "Автоповторы исчерпаны. Проверьте настройки получателя.",
  ).waitFor();
  await click("Настроить", main);
  assert.equal(await input("Значение заголовка").inputValue(), "");
  await input("Значение заголовка").fill("Bearer " + process.env.CRM_KEY);
  await save();
  await click("Повторить отправку");
  await text("HTTP 200").waitFor();
  await text("HTTP 401").waitFor();
  await page.getByText(/Тестовое событие принято/).waitFor();
  assert.equal(await page.locator(".attempt").count(), 2);
  console.log(
    "UI: no-room setup, HTTP 401, masked secret replacement, manual retry, response history OK",
  );
  await main.getByRole("switch").click();
  await text("Отключён", main).waitFor();
  assert.ok(await btn("Отправить тест", main).isDisabled());
  await main.getByRole("switch").click();
  await text("Включён", main).waitFor();
  await click("Добавить вебхук", page.locator("header"));
  await input("Название").fill("Уведомления");
  await input("URL получателя").fill(endpoint);
  await click("Заголовок", dialog);
  await input("Значение заголовка").fill("Bearer " + process.env.CRM_KEY);
  await input("Изменение").uncheck();
  await input("Отмена").uncheck();
  await save("Создать вебхук");
  await card("Уведомления").waitFor();
  await page.reload();
  await card("Уведомления").waitFor();
  assert.equal(await card("Уведомления").locator(".tags span").count(), 1);
  await click("Отправить тест", card("Уведомления"));
  await text("HTTP 200").waitFor();
  await page.getByLabel("Получатель").selectOption({ label: "Уведомления" });
  await page.locator(".log-row").nth(1).waitFor({ state: "detached" });
  await page.getByLabel("Только ошибки").check();
  await text("Неудачных отправок нет.").waitFor();
  console.log(
    "UI: disable, enable, second subscription, filters, selected events, persistence OK",
  );
  const date = new Date(Date.now() + 86400000).toISOString().slice(0, 10);
  const room = (
    await post(root + "/rooms", {
      name: "Лофт",
      color: 1,
      area: 45,
      rate: 1500,
      week: Array(7).fill({ start: 0, end: 1440 }),
      rules: [],
    })
  ).id;
  const booking = (
    await post(root + "/bookings", {
      room,
      date,
      start: 900,
      end: 960,
      name: "Тестовый клиент",
    })
  ).id;
  await page.reload();
  await click("Входящие");
  await page.getByLabel("Дата брони").fill(date);
  const select = page.getByLabel("Бронь", { exact: true });
  for (const status of ["paid", "confirmed", "cancelled"]) {
    await select.selectOption(booking);
    await page.getByLabel("Статус", { exact: true }).selectOption(status);
    if (status === "cancelled") page.once("dialog", (d) => d.accept());
    await click("Отправить");
    await page.waitForFunction(
      () => document.querySelector('[aria-label="Бронь"]').value === "",
    );
    const list = await (await req.get(endpointAPI + "mine")).json();
    assert.equal(list.find((x) => x.id === booking).status, status);
  }
  console.log("UI: incoming payment, reversal and cancellation OK");
  await click("Исходящие");
  await page.locator(".log-row .badge.success").nth(6).waitFor();
  await checksize();
  await shot("integration");
  await page.setViewportSize({ width: 390, height: 844 });
  await checksize();
  await shot("mobile");
  await click("Настроить", main);
  await checksize();
  await shot("mobile-form");
  await click("Закрыть", dialog);
  assert.deepEqual(errors, []);
  console.log(
    "UI: outgoing created x2, updated x2, cancelled x1, test x2, mobile view OK",
  );
} finally {
  await shot("last");
  await browser.close();
}
