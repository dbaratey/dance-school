import { ref } from "vue";
import {
  Layers,
  Waves,
  Leaf,
  Sun,
  Flower2,
  Moon,
  Sparkles,
  Mountain,
} from "lucide-vue-next";
export const icons = [
  Layers,
  Waves,
  Leaf,
  Sun,
  Flower2,
  Moon,
  Sparkles,
  Mountain,
];
export const days = ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"];
export const demoPhone = "+70000000000";
export async function api(
  path,
  body,
  method = body ? "POST" : "GET",
  headers = {},
) {
  const res = await fetch("/api/" + path, {
    method,
    headers: { "Content-Type": "application/json", ...headers },
    body: body ? JSON.stringify(body) : undefined,
  });
  const v = await res.json();
  if (!res.ok)
    throw Object.assign(new Error(v.error || "Не удалось выполнить запрос"), {
      status: res.status,
    });
  return v;
}
export const pad = (n) => String(n).padStart(2, "0");
export const clock = (m) => pad(Math.floor(m / 60)) + ":" + pad(m % 60);
export const intervals = Array.from({ length: 49 }, (_, i) => i * 30);
export const duration = (m) =>
  [m >= 60 ? Math.floor(m / 60) + " ч" : "", m % 60 ? "30 мин" : ""]
    .join(" ")
    .trim();
export const rub = (n) => n.toLocaleString("ru-RU") + " ₽";
export const tel = (p) =>
  p?.replace(/^(\+7)(\d{3})(\d{3})(\d{2})(\d{2})$/, "$1 $2 $3-$4-$5");
export const plus = (d, i) =>
  new Date(Date.parse(d) + 86400000 * i).toISOString().slice(0, 10);
export const dow = (d) => (new Date(d).getUTCDay() + 6) % 7;
export const pretty = (d, options = { day: "numeric", month: "long" }) =>
  new Date(d).toLocaleDateString("ru", { ...options, timeZone: "UTC" });
export const now = ref(0);
let offset = 0;
export function sync(t) {
  offset = Date.parse(t) - Date.now();
  tick();
}
let minuteTimer;
function tick() {
  clearTimeout(minuteTimer);
  now.value = Date.now() + offset + 10800000;
  minuteTimer = setTimeout(tick, 60000 - (now.value % 60000));
}
tick();
document.addEventListener("visibilitychange", tick);
export const today = () => new Date(now.value).toISOString().slice(0, 10);
export const future = (d, m) => Date.parse(d) + m * 60000 > now.value;
export const free = (r, d, t, end, list, id) => {
  const h = r?.week[dow(d)];
  return (
    h &&
    t >= h.start &&
    end <= h.end &&
    future(d, t) &&
    !list.some(
      (b) =>
        (!id || id !== b.id) &&
        b.date === d &&
        r.id === b.room &&
        b.start < end &&
        b.end > t,
    )
  );
};
export const base = (id) => "businesses/" + id;
export const calendar = (id, date, week = false, pub = false, duration = 0) =>
  api(
    base(id) +
      "?date=" +
      date +
      "&days=" +
      (week ? 7 : 1) +
      (pub ? "&view=public&duration=" + duration : ""),
  );
