import { chromium } from "playwright-core";
import assert from "node:assert/strict";

const baseURL = process.env.TAKT_URL;
assert(baseURL && new URL(baseURL).hostname === "127.0.0.1");
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const admin = await browser.newContext({
  baseURL,
  viewport: { width: 1366, height: 900 },
});
const page = await admin.newPage();
page.setDefaultTimeout(4000);
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
const button = (name) => page.getByRole("button", { name, exact: true });
const cell = (time, col = 0) =>
  page
    .locator(".track")
    .nth(col)
    .locator('.slot[aria-label$=" ' + time + '"]');
const preview = page.locator(".slot-preview");
const post = async (path, data) => {
  const res = await admin.request.post("/api/" + path, { data });
  assert.equal(res.status(), 200, path);
  return res.json();
};
async function drag(from, to) {
  await from.hover();
  await page.mouse.down();
  const box = await to.boundingBox();
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, {
    steps: 5,
  });
  await preview.waitFor();
}
async function checkForm(start, length) {
  await page.locator(".dialog .inset").waitFor();
  assert.equal(
    await page.getByLabel("Начало, МСК").inputValue(),
    String(start),
  );
  assert.equal(
    await page.locator(".dialog").getByLabel("Длительность").inputValue(),
    String(length),
  );
}
try {
  await post("login", {
    phone: "+79" + String(Date.now()).slice(-9),
    code: "0000",
  });
  const { id } = await post("businesses", { name: "Студия танца" });
  const root = "businesses/" + id;
  for (const [color, name] of ["Лофт", "Океан"].entries())
    await post(root + "/rooms", {
      name,
      color,
      area: 50,
      rate: 1000,
      week: Array(7).fill({ start: color ? 540 : 480, end: 1380 }),
      rules: [],
    });
  await page.goto("/");
  await page.locator(".live.online").waitFor();
  await button("Вперёд").click();
  await cell("09:00").waitFor();
  await drag(cell("09:00"), cell("10:00"));
  assert.match(await preview.innerText(), /09:00 – 10:30/);
  await page.screenshot({ path: "../.local/qa/selection.png" });
  await page.mouse.up();
  await checkForm(540, 90);
  assert.match(await page.locator(".dialog .inset").innerText(), /1\s500/);
  await page.getByLabel("Имя клиента").fill("Анна");
  await page.getByLabel("Телефон клиента").fill("+70000012345");
  await button("Забронировать").click();
  await page.locator(".event").getByText("Анна").waitFor();
  assert.match(await page.locator(".event").innerText(), /09:00 – 10:30/);
  await drag(cell("11:30"), cell("08:30"));
  await page.mouse.up();
  await checkForm(630, 90);
  await button("Закрыть").click();
  await drag(cell("10:00", 1), cell("08:30", 0));
  await page.mouse.up();
  await checkForm(540, 90);
  assert.match(
    await page.locator(".dialog option:checked").first().innerText(),
    /Океан/,
  );
  await button("Закрыть").click();
  await drag(cell("10:00", 1), cell("11:30", 1));
  await page.keyboard.press("Escape");
  await page.mouse.up();
  assert.equal(await page.locator(".dialog,.slot-preview").count(), 0);
  await cell("11:00").click();
  await checkForm(660, 60);
  await button("Закрыть").click();
  await cell("11:00").press("Enter");
  await checkForm(660, 60);
  const room = await page.locator(".dialog select").first().inputValue();
  const date = await page.locator('.dialog input[type="date"]').inputValue();
  await button("Закрыть").click();
  await drag(cell("11:00"), cell("12:00"));
  await post(root + "/bookings", {
    room,
    date,
    start: 690,
    end: 720,
    name: "Мария",
  });
  await preview.waitFor({ state: "detached" });
  await page.mouse.up();
  assert.equal(await page.locator(".dialog").count(), 0);
  await page.locator(".event").getByText("Мария").waitFor();
  console.log(
    "Day selection, saving, price, boundaries, room, cancel, click and keyboard OK",
  );
  await button("Неделя").click();
  await page.locator(".track").nth(6).waitFor();
  await button("Вперёд").click();
  await page.locator(".timetable").evaluate((el) => el.scrollTo(0, 0));
  const day = (await cell("10:30", 2).getAttribute("aria-label")).split(" ")[1];
  await drag(cell("10:30", 2), cell("09:00", 2));
  await page.mouse.up();
  await checkForm(540, 120);
  assert.equal(
    await page.locator('.dialog input[type="date"]').inputValue(),
    day,
  );
  await button("Закрыть").click();
  await cell("09:00", 2).hover();
  await page.mouse.down();
  const grid = await page.locator(".timetable").boundingBox();
  await page.mouse.move(grid.x + grid.width / 2, grid.y + grid.height - 3);
  await page.waitForFunction(
    () => document.querySelector(".timetable").scrollTop > 800,
  );
  const label = await preview.locator("b").boundingBox();
  assert(label.y > grid.y + 76 && label.y < grid.y + grid.height);
  await page.screenshot({ path: "../.local/qa/selection-week.png" });
  await page.mouse.up();
  await page.locator(".dialog .inset").waitFor();
  assert(
    Number(
      await page.locator(".dialog").getByLabel("Длительность").inputValue(),
    ) > 300,
  );
  assert.deepEqual(errors, []);
  console.log("Reverse week selection, date and edge scroll OK");
} finally {
  await browser.close();
}
