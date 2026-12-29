import jsQR from "jsqr";
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const base = process.env.TAKT_URL;
assert(
  base &&
    new URL(base).hostname === "127.0.0.1" &&
    process.env.PLATFORM_ADMIN_KEY,
);
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await browser.newContext({
  viewport: { width: 1366, height: 850 },
});
const pub = await browser.newContext({ viewport: { width: 390, height: 844 } });
const p = await ctx.newPage(),
  owner = await ctx.newPage(),
  client = await pub.newPage();
const errors = [];
for (const t of [p, owner, client]) {
  t.setDefaultTimeout(5200);
  t.on("pageerror", (err) => errors.push(err.message));
}
const click = (t, name) => t.getByRole("button", { name, exact: true }).click();
const fill = (t, label, value) =>
  t.getByLabel(label, { exact: true }).fill(value);
const wait = (text) => p.getByText(text, { exact: true }).waitFor();
const shot = async (n) => p.screenshot({ path: "../.local/qa/" + n + ".png" });
const api = async (path, data) => {
  const r = await ctx.request.post(base + "/api/" + path, { data });
  assert.equal(r.status(), 200, path);
  return r.json();
};
const number = "+79" + String(Date.now()).slice(-9);
const title = "Школа танцев " + number.slice(-4);
const dialog = p.locator("dialog[open]");
const width = async () =>
  assert(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
  );
try {
  await p.goto(base + "/");
  await wait("Панель студии");
  await p.getByLabel("Телефон", { exact: true }).waitFor();
  await shot("studio-login");
  const panels = p.getByRole("navigation", { name: "Выбор панели" });
  await panels.getByRole("link", { name: /Платформа/ }).click();
  await wait("Панель платформы");
  assert.equal(new URL(p.url()).pathname, "/platform");
  assert.equal(
    await panels.locator('[aria-current="page"]').getAttribute("href"),
    "/platform",
  );
  await shot("platform-login");
  await fill(p, "Ключ администратора", process.env.PLATFORM_ADMIN_KEY);
  await click(p, "Войти в панель");
  await wait("Реестр студий");
  await click(p, "Подключить студию");
  await fill(p, "Название студии", title);
  await fill(p, "Телефон администратора бизнеса", number);
  await click(p, "Создать и назначить администратора");
  await wait("Единицы учёта");
  await click(p, "Закрыть");
  await api("login", { phone: number, code: "0000" });
  const me = await (await ctx.request.get(base + "/api/me")).json();
  assert.equal(me.role, "business_admin");
  assert.equal(me.businesses.length, 1);
  const id = me.businesses[0].id;
  const root = "businesses/" + id;
  const { id: room } = await api(root + "/rooms", {
    name: "Зал",
    area: 40,
    rate: 900,
    color: 0,
    week: Array(7).fill({ start: 0, end: 1440 }),
    rules: [],
  });
  const date = new Date(Date.now() + 36 * 3600000).toISOString().slice(0, 10);
  await api(root + "/bookings", {
    date,
    room,
    start: 720,
    end: 780,
    name: "Клиент",
  });
  await owner.goto(base + "/platform");
  await owner.getByRole("link", { name: "Панель студии" }).click();
  await owner.locator(".live.online").waitFor();
  await owner.getByText("Администратор студии", { exact: true }).waitFor();
  await owner.getByRole("link", { name: "Панель платформы" }).click();
  await owner.getByText("Реестр студий", { exact: true }).waitFor();
  await owner.getByRole("link", { name: "Панель студии" }).click();
  await owner.locator(".live.online").waitFor();
  await fill(owner, "Дата", date);
  await owner.locator(".event").waitFor();
  await client.goto(base + "/b/" + id);
  await client.locator(".live.online").waitFor();
  await fill(client, "Дата", date);
  await client.locator(".choice").first().waitFor();
  await p.reload();
  await wait("Реестр студий");
  const month = date.slice(0, 7);
  if ((await p.getByLabel("Расчётный месяц").inputValue()) !== month) {
    const changed = p.waitForResponse((r) =>
      r.url().endsWith("month=" + month),
    );
    await fill(p, "Расчётный месяц", month);
    await changed;
  }
  await fill(p, "Поиск студии", title);
  await click(p, "Управление · " + title);
  assert.equal(await dialog.getByLabel("За бронь, ₽").inputValue(), "20");
  assert.match(
    await dialog.locator(".gift").innerText(),
    /Осталось 80.*из 100/,
  );
  await fill(p, "Базовая плата, ₽", "1000");
  await fill(p, "За зал, ₽", "250");
  await fill(p, "За бронь, ₽", "12.50");
  await click(p, "Сохранить тариф");
  await wait("Тариф сохранён");
  assert.match(await dialog.locator(".balance").innerText(), /1\s262,5/);
  await shot("platform-rates");
  const billing = await ctx.newPage();
  billing.setDefaultTimeout(5000);
  billing.on("pageerror", (err) => errors.push(err.message));
  await billing.goto(base + "/#subscription");
  await billing.getByLabel("Расчётный месяц").waitFor();
  await fill(billing, "Расчётный месяц", month);
  await billing.getByText("Реквизиты ещё не заданы").waitFor();
  await click(p, "Реквизиты");
  for (const [label, value] of [
    ["Получатель", "ООО Тестовая студия"],
    ["ИНН", "7701234560"],
    ["КПП", "770101001"],
    ["Расчётный счёт", "40702810600000000001"],
    ["Банк получателя", "Тестовый банк"],
    ["БИК", "044525999"],
    ["Корреспондентский счёт", "30101810600000000999"],
  ])
    await fill(p, label, value);
  p.once("dialog", (d) => d.accept());
  await click(p, "Сохранить реквизиты");
  await wait("Реквизиты сохранены");
  await shot("bank-settings");
  const code = async (t, sum) => {
    const img = t.getByAltText("QR-код оплаты подписки");
    await img.waitFor();
    const [size, bytes] = await img.evaluate(async (el) => {
      await el.decode();
      const canvas = document.createElement("canvas");
      const size = (canvas.width = canvas.height = el.naturalWidth);
      const c = canvas.getContext("2d");
      c.drawImage(el, 0, 0);
      const data = c.getImageData(0, 0, size, size).data;
      let binary = "";
      for (let i = 0; i < data.length; i += 32000)
        binary += String.fromCharCode(...data.subarray(i, i + 32000));
      return [size, btoa(binary)];
    });
    const text = jsQR(
      new Uint8ClampedArray(Buffer.from(bytes, "base64")),
      size,
      size,
    )?.data;
    assert.equal(
      text,
      "ST00012|Name=ООО Тестовая студия|PersonalAcc=40702810600000000001|BankName=Тестовый банк|BIC=044525999|CorrespAcc=30101810600000000999|PayeeINN=7701234560|KPP=770101001|Sum=" +
        sum +
        "|Purpose=Оплата подписки Такт за " +
        month +
        ", студия " +
        id,
    );
  };
  await p.getByText("Показать QR-код для проверки").click();
  await code(p, 125000);
  await click(billing, "Обновить расчёт");
  await code(billing, 125000);
  await billing.screenshot({ path: "../.local/qa/billing.png" });
  const refreshBill = async () => {
    await Promise.all([
      billing.waitForResponse((r) => r.url().includes("/subscription?month=")),
      click(billing, "Обновить расчёт"),
    ]);
  };
  await click(p, "Платежи");
  await fill(p, "Сумма, ₽", "500");
  await fill(p, "Комментарий", "Банковский перевод");
  await click(p, "Учесть оплату");
  await wait("Оплата учтена");
  await wait("Банковский перевод");
  assert.match(await dialog.locator(".balance").innerText(), /750/);
  await shot("platform-payment");
  await refreshBill();
  await billing.locator(".total").getByText(/750/).waitFor();
  await billing.setViewportSize({ width: 390, height: 844 });
  await code(billing, 75000);
  await billing.getByAltText("QR-код оплаты подписки").scrollIntoViewIfNeeded();
  await billing.screenshot({ path: "../.local/qa/billing-mobile.png" });
  assert(
    await billing.evaluate(
      () =>
        document.documentElement.scrollWidth <= innerWidth &&
        document.querySelector(".billing").scrollWidth <=
          document.querySelector(".billing").clientWidth,
    ),
  );
  const download = billing.waitForEvent("download");
  await billing.getByText("Скачать QR-код").click();
  assert.match((await download).suggestedFilename(), /\.png$/);
  await click(p, "Весь остаток");
  await click(p, "Учесть оплату");
  await dialog.locator(".payment").nth(1).waitFor();
  await refreshBill();
  await billing.getByText("Подписка оплачена").waitFor();
  assert.equal(await billing.locator(".qr img").count(), 0);
  assert.match(
    await dialog.locator(".balance div").last().innerText(),
    /\b0\s₽/,
  );
  p.once("dialog", (d) => d.accept());
  await dialog.getByRole("button", { name: "Аннулировать" }).first().click();
  await wait("Запись аннулирована");
  await refreshBill();
  await code(billing, 75000);
  await click(p, "Тариф");
  await click(p, "За день");
  assert.equal(await dialog.getByLabel("База за день, ₽").inputValue(), "0");
  assert.equal(await dialog.getByLabel("За бронь, ₽").inputValue(), "12.5");
  await fill(p, "База за день, ₽", "700");
  await fill(p, "Зал за день, ₽", "100");
  await click(p, "За месяц");
  assert.equal(
    await dialog.getByLabel("Базовая плата, ₽").inputValue(),
    "1000",
  );
  await click(p, "За день");
  assert.equal(await dialog.getByLabel("База за день, ₽").inputValue(), "700");
  await click(p, "Сохранить тариф");
  await wait("Тариф сохранён");
  await shot("daily");
  await refreshBill();
  await billing.getByText("Подневный тариф").waitFor();
  const currentMonth =
    new Date(Date.now() + 3 * 3600000).toISOString().slice(0, 7) === month;
  if (currentMonth) await code(billing, 30000);
  else await billing.getByText("Переплата").waitFor();
  await billing.screenshot({ path: "../.local/qa/daily-business.png" });
  await click(p, "Закрыть");
  await click(p, "Управление · " + title);
  assert.equal(
    await dialog
      .getByRole("button", { name: "За день", exact: true })
      .getAttribute("aria-pressed"),
    "true",
  );
  assert.equal(await dialog.getByLabel("База за день, ₽").inputValue(), "700");
  console.log(
    "Daily: mode switch, rate drafts, QR, persistence, administrator and owner totals OK",
  );
  console.log(
    "Bank transfer: QR decoded from preview and business page, download, partial, full, void OK",
  );
  console.log(
    "Platform: independent account, business onboarding, monthly units, partial and full payments, void OK",
  );
  await click(p, "Подключение");
  p.once("dialog", (d) => d.accept());
  await click(p, "Приостановить запись");
  await wait("Приём записей приостановлен");
  await refreshBill();
  await billing.getByText("Переплата").waitFor();
  assert.equal(await billing.locator(".qr img").count(), 0);
  await owner.locator(".pause-banner").waitFor();
  await client.locator(".pause-banner").waitFor();
  assert.equal(await owner.locator(".slot:enabled").count(), 0);
  assert.equal(await client.locator(".choice:enabled").count(), 0);
  assert.equal(
    await owner.getByRole("button", { name: "Новая бронь" }).isEnabled(),
    false,
  );
  await owner.locator(".event").first().click();
  await click(owner, "Отметить оплату");
  await owner.locator(".dialog").waitFor({ state: "detached" });
  p.once("dialog", (d) => d.accept());
  await click(p, "Возобновить запись");
  await wait("Приём записей возобновлён");
  await client.locator(".choice:enabled").first().waitFor();
  await click(p, "Закрыть");
  await fill(p, "Поиск студии", "");
  await shot("platform");
  await p.setViewportSize({ width: 390, height: 844 });
  await width();
  await shot("platform-mobile");
  await click(p, "Управление · " + title);
  await width();
  await shot("platform-rates-mobile");
  await refreshBill();
  if (currentMonth) await code(billing, 30000);
  await click(p, "За месяц");
  assert.equal(await dialog.getByLabel("За зал, ₽").inputValue(), "250");
  await click(p, "Сохранить тариф");
  await wait("Тариф сохранён");
  await refreshBill();
  await billing.getByText("Месячный тариф").waitFor();
  await code(billing, 75000);
  await billing.close();
  console.log(
    "Daily: pause, resume, return to monthly with payments and QR OK",
  );
  await click(p, "Реквизиты");
  await shot("bank-mobile");
  assert.equal(
    await p.getByLabel("Расчётный счёт", { exact: true }).inputValue(),
    "40702810600000000001",
  );
  p.once("dialog", (d) => d.accept());
  await click(p, "Удалить реквизиты");
  await wait("Реквизиты удалены");
  assert.equal(
    await p.getByLabel("Расчётный счёт", { exact: true }).inputValue(),
    "",
  );
  await click(p, "Закрыть");
  await click(p, "Выйти из платформы");
  await wait("Панель платформы");
  assert.equal(
    (await (await ctx.request.get(base + "/api/me")).json()).phone,
    number,
  );
  assert.equal(
    (await ctx.request.get(base + "/api/platform/businesses")).status(),
    401,
  );
  await width();
  await panels.getByRole("link", { name: /Студия/ }).click();
  await click(p, "Меню");
  await p.getByRole("link", { name: "Панель платформы" }).click();
  await wait("Панель платформы");
  await p.getByLabel("Ключ администратора", { exact: true }).waitFor();
  await width();
  await shot("platform-mobile-login");
  assert.deepEqual(errors, []);
  console.log(
    "Platform: pause, continued booking management, resume, mobile, logout isolation OK",
  );
} catch (e) {
  await shot("platform-error");
  console.log((await p.locator("body").innerText()).slice(-420));
  throw e;
} finally {
  await browser.close();
}
