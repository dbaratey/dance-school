import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const base = process.env.TAKT_URL;
assert(base && new URL(base).hostname === "127.0.0.1");
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const admin = await browser.newContext({
  viewport: { width: 1366, height: 900 },
});
const visitor = await browser.newContext({
  viewport: { width: 390, height: 844 },
});
const p = await admin.newPage(),
  c = await visitor.newPage();
const errors = [];
for (const page of [p, c]) {
  page.setDefaultTimeout(3500);
  page.on("pageerror", (err) => errors.push(err.message));
}
const api = async (path, data, method = "POST", headers = {}) => {
  const res = await admin.request.fetch(base + "/api/" + path, {
    method,
    headers,
    data,
  });
  assert.equal(res.status(), 200, path);
  return res.json();
};
const btn = (page, name) => page.getByRole("button", { name, exact: true });
const shot = async (name) =>
  p.screenshot({ path: "../.local/qa/" + name + ".png" });
try {
  await api("login", {
    phone: "+79" + String(Date.now()).slice(-9),
    code: "0000",
  });
  const { id } = await api("businesses", { name: "Студия танца" });
  const root = "businesses/" + id;
  const settings = {
    name: "Зал",
    area: 40,
    rate: 900,
    color: 0,
    week: Array(7).fill({ start: 0, end: 1440 }),
    rules: [],
  };
  const { id: room } = await api(root + "/rooms", settings);
  const { key } = await api(root + "/integration", undefined, "GET");
  await p.goto(base);
  await p.locator(".live.online").waitFor();
  await p.locator(".now-time").waitFor();
  await btn(p, "Неделя").click();
  await p.locator(".track").nth(6).waitFor();
  assert.equal(await p.locator(".timeline").count(), 1);
  await shot("live-week");
  await btn(p, "День").click();
  await btn(p, "Вперёд").click();
  const date = await p.getByLabel("Дата", { exact: true }).inputValue();
  await c.goto(base + "/b/" + id);
  await c.locator(".live.online").waitFor();
  await btn(c, "Вперёд").click();
  await btn(c, "12:00").click();
  await c.getByLabel("Ваше имя").fill("Мария");
  await c.locator(".dialog .inset").waitFor();
  await p.locator(".timetable").evaluate((el) => (el.scrollTop = 950));
  const scroll = await p.locator(".timetable").evaluate((el) => el.scrollTop);
  let begin = Date.now();
  const { id: bookingId } = await api(root + "/bookings", {
    date,
    room,
    start: 720,
    end: 780,
    name: "Ольга",
  });
  await p.locator(".event").waitFor();
  await c.getByRole("alert").waitFor();
  assert.equal(await c.getByLabel("Ваше имя").inputValue(), "Мария");
  assert.equal(await btn(c, "Забронировать").isEnabled(), false);
  assert.equal(
    await p.locator(".timetable").evaluate((el) => el.scrollTop),
    scroll,
  );
  console.log(
    "Live creation and conflict in mobile form in",
    Date.now() - begin,
    "ms, draft and scroll preserved",
  );
  await c.screenshot({ path: "../.local/qa/live-conflict.png" });
  await p.locator(".event").click();
  const incoming = (status) =>
    api(
      "webhooks/" + id,
      { eventId: "live-" + status, bookingId, status },
      "POST",
      { Authorization: "Bearer " + key },
    );
  await incoming("paid");
  await p.locator(".dialog").getByText("Оплачено", { exact: true }).waitFor();
  await btn(p, "Закрыть").click();
  await btn(p, "Неделя").click();
  await p.locator(".track").nth(6).waitFor();
  await api(
    root + "/bookings/" + bookingId,
    { date, room, start: 840, end: 900, version: 2 },
    "PATCH",
  );
  await p.locator(".event").getByText("14:00 – 15:00").waitFor();
  await c.getByRole("alert").waitFor({ state: "detached" });
  await c.locator(".dialog .inset").waitFor();
  assert.equal(await c.getByLabel("Ваше имя").inputValue(), "Мария");
  await btn(c, "Закрыть").click();
  assert.equal(await btn(c, "14:00").count(), 0);
  await p.locator(".event").click();
  await btn(p, "Перенести бронь").click();
  await p.locator(".dialog select").first().waitFor();
  await incoming("cancelled");
  await p.getByText(/Бронь изменена или отменена/).waitFor();
  assert.equal(await btn(p, "Перенести").isEnabled(), false);
  await btn(p, "Закрыть").click();
  await p.locator(".event").waitFor({ state: "detached" });
  await btn(c, "14:00").waitFor();
  console.log(
    "Live payment in open details, week move, webhook cancellation and freed public time OK",
  );
  await api(
    root + "/rooms/" + room,
    { ...settings, rate: 1700, name: "Лофт" },
    "PUT",
  );
  await c.getByRole("heading", { name: "Лофт" }).waitFor();
  assert.match(await btn(c, "14:00").innerText(), /1\s700/);
  await btn(p, "День").click();
  await btn(p, "Сегодня").click();
  await p.locator(".now-time").waitFor();
  await shot("live-day");
  // Midnight is already past at any time on the current Moscow date.
  const midnight = p.locator('.slot[aria-label$=" 00:00"]').first();
  assert.equal(await midnight.isDisabled(), true);
  assert.equal(await midnight.getAttribute("aria-description"), "Время прошло");
  await p.locator(".schedule-key").getByText("Время прошло").waitFor();
  await midnight.hover();
  await midnight.getByText("Время прошло").waitFor();
  await midnight.click({ force: true });
  assert.equal(await p.locator(".dialog").count(), 0);
  await btn(p, "Назад").click();
  assert.equal(await p.locator(".slot.past").count(), 48);
  assert.equal(await p.locator(".slot:enabled").count(), 0);
  await btn(p, "Сегодня").click();
  await btn(p, "Вперёд").click();
  assert.equal(await p.locator(".slot.past").count(), 0);
  assert.equal(await p.locator(".slot:enabled").count(), 48);
  console.log("Past slots marked and disabled, future slots available");
  let blocked = 0;
  await c.route("**/changes", (route) => {
    blocked++;
    if (blocked === 1)
      return route.fulfill({ status: 503, body: "Unavailable" });
    return route.continue();
  });
  await c.reload();
  await c.locator(".live:not(.online)").waitFor();
  await api(
    root + "/rooms/" + room,
    { ...settings, name: "После обрыва" },
    "PUT",
  );
  await c.locator(".live.online").waitFor({ timeout: 8000 });
  await c.getByRole("heading", { name: "После обрыва" }).waitFor();
  assert(blocked >= 2);
  console.log("Reconnected and caught up after unavailable stream OK");
  assert.deepEqual(errors, []);
  console.log("Live room and price, today's marker in day/week OK");
} finally {
  await browser.close();
}
