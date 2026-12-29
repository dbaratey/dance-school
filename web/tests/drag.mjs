import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const baseURL = process.env.TAKT_URL;
assert(baseURL && new URL(baseURL).hostname === "127.0.0.1");
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await browser.newContext({
  baseURL,
  viewport: { width: 1440, height: 940 },
});
const p = await ctx.newPage();
p.setDefaultTimeout(4500);
const errors = [];
p.on("pageerror", (err) => errors.push(err.message));
const button = (name) => p.getByRole("button", { name, exact: true });
const card = p.locator(".event").filter({ hasText: "Алина" });
const preview = p.locator(".slot-preview");
const api = async (path, data, method = "POST") => {
  const res = await ctx.request.fetch("/api/" + path, { data, method });
  assert.equal(res.status(), 200, path + " " + (await res.text()));
  return res.json();
};
async function drag(rows, cols = 0, edge = "") {
  const el = edge ? card.locator('[data-edge="' + edge + '"]') : card;
  await el.hover();
  const bounds = await el.boundingBox();
  const width = (await p.locator(".track").first().boundingBox()).width;
  const height = (await p.locator(".slot").first().boundingBox()).height;
  await p.mouse.down();
  await p.mouse.move(
    bounds.x + bounds.width / 2 + cols * width,
    bounds.y + bounds.height / 2 + rows * height,
    { steps: 6 },
  );
  await preview.waitFor();
}
async function saved(time, col) {
  await p.locator(".timetable:not([inert])").waitFor();
  await p
    .locator(".track")
    .nth(col)
    .locator(".event")
    .filter({ hasText: "Алина" })
    .getByText(time)
    .waitFor();
}
try {
  await api("login", {
    phone: "+79" + String(Date.now()).slice(-9),
    code: "0000",
  });
  const { id } = await api("businesses", { name: "Студия танца" });
  const root = "businesses/" + id;
  const rooms = [];
  for (const [color, name] of ["Лофт", "Океан"].entries())
    rooms.push(
      (
        await api(root + "/rooms", {
          name,
          color,
          area: 45,
          rate: color ? 1500 : 1000,
          week: Array(7).fill({ start: color ? 540 : 480, end: 1380 }),
          rules: [],
        })
      ).id,
    );
  await p.goto("/");
  await p.locator(".live.online").waitFor();
  await button("Вперёд").click();
  const date = await p.getByLabel("Дата", { exact: true }).inputValue();
  const booking = { date, room: rooms[0], name: "Алина", start: 540, end: 600 };
  const { id: bid } = await api(root + "/bookings", booking);
  await api(root + "/bookings", {
    ...booking,
    name: "Ирина",
    start: 720,
    end: 780,
  });
  await card.waitFor();
  await card.click();
  await button("Отметить оплату").click();
  await card.getByLabel("Оплачено").waitFor();
  await drag(2, 1);
  assert.match(await preview.innerText(), /10:00 – 11:00/);
  await p.screenshot({ path: "../.local/qa/booking-move.png" });
  await p.mouse.up();
  await saved("10:00 – 11:00", 1);
  assert.match(await p.locator(".toast").innerText(), /1\s000.*→.*1\s500/);
  assert.match(await card.innerText(), /1\s500/);
  await card.getByLabel("Оплачено").waitFor();
  await drag(2, 0, "end");
  await p.mouse.up();
  await saved("10:00 – 12:00", 1);
  assert.match(await card.innerText(), /3\s000/);
  await drag(-1, 0, "start");
  await p.mouse.up();
  await saved("09:30 – 12:00", 1);
  await p.locator(".toast button").click();
  await saved("10:00 – 12:00", 1);
  await drag(1, -1);
  await preview.getByText("Время занято").waitFor();
  await p.mouse.up();
  await p.locator(".toast").getByText("Время занято").waitFor();
  await drag(-3);
  await preview.getByText("Зал закрыт").waitFor();
  await p.mouse.up();
  await drag(1);
  await p.keyboard.press("Escape");
  await p.mouse.up();
  await saved("10:00 – 12:00", 1);
  await drag(-3, 0, "end");
  await p.mouse.up();
  await saved("10:00 – 10:30", 1);
  await drag(-1, -1);
  await p.mouse.up();
  await saved("09:30 – 10:00", 0);
  await p.reload();
  await button("Вперёд").click();
  await saved("09:30 – 10:00", 0);
  console.log(
    "Move, both edges, paid status, rate, undo, conflicts, 30 min and reload OK",
  );
  await drag(1);
  const current = (
    await api(root + "?date=" + date + "&days=1", undefined, "GET")
  ).bookings.find((b) => b.id === bid);
  await api(
    root + "/bookings/" + bid,
    { version: current.version, status: "confirmed" },
    "PATCH",
  );
  await preview.waitFor({ state: "detached" });
  await p.mouse.up();
  await saved("09:30 – 10:00", 0);
  await button("Неделя").click();
  await p.locator(".track").nth(6).waitFor();
  await button("Вперёд").click();
  await p.locator(".timetable").evaluate((el) => el.scrollTo(0, 0));
  const day = async (i) =>
    (
      await p
        .locator(".track")
        .nth(i)
        .locator(".slot")
        .first()
        .getAttribute("aria-label")
    ).split(" ")[1];
  const next = await day(3);
  await api(root + "/bookings", { ...booking, date: await day(2) });
  await saved("09:00 – 10:00", 2);
  await drag(3, 1);
  await p.mouse.up();
  await saved("10:30 – 11:30", 3);
  const result = await api(
    root + "?date=" + next + "&days=1",
    undefined,
    "GET",
  );
  assert.equal(result.bookings[0].start, 630);
  assert.deepEqual(errors, []);
  console.log("Concurrent update and weekly move OK");
} catch (e) {
  console.log(errors, (await p.locator("body").innerText()).slice(-600));
  await p.screenshot({ path: "../.local/qa/booking-failure.png" });
  throw e;
} finally {
  await browser.close();
}
