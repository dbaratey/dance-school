<script setup>
import { computed, ref, watch, nextTick, onMounted } from "vue";
import {
  Clock3,
  Plus,
  CircleCheck,
  Clock4,
  MousePointer2,
  Move,
} from "lucide-vue-next";
import { useSlotSelection } from "./slotSelection";
import {
  days,
  dow,
  clock,
  duration,
  rub,
  icons,
  plus,
  pretty,
  today,
  future,
  now,
} from "./ui";
const props = defineProps({
  rooms: Array,
  list: Array,
  date: String,
  week: Boolean,
  suspended: Boolean,
  saving: Boolean,
});
const emit = defineEmits(["add", "open", "change", "blocked"]);
const box = ref();
const columns = computed(() =>
  Array.from({ length: props.week ? 7 : props.rooms.length }, (_, i) => {
    const date = plus(props.date, props.week ? i : 0),
      r = props.rooms[props.week ? 0 : i];
    return {
      r,
      date,
      h: r.week[dow(date)],
      events: props.list.filter((b) => b.room === r.id && b.date === date),
    };
  }),
);
const hours = computed(() => {
  const c = columns.value;
  const spans = c.flatMap((v) => [v.h, ...v.events]).filter((x) => x.end);
  const a = spans.length
    ? Math.floor(Math.min(...spans.map((s) => s.start)) / 60)
    : 8;
  const b = spans.length
    ? Math.ceil(Math.max(...spans.map((s) => s.end)) / 60)
    : 22;
  return Array.from({ length: b - a }, (_, i) => (i + a) * 60);
});
const slots = computed(() => hours.value.flatMap((h) => [h, h + 30]));
const tracks = computed(() =>
  columns.value.map((c) => ({
    ...c,
    cells: slots.value.map((t) => {
      const closed = t < c.h.start || t >= c.h.end;
      const past = !closed && !future(c.date, t);
      const occupied = c.events.some((b) => t >= b.start && t < b.end);
      const available = !props.suspended && !closed && !past && !occupied;
      return { t, closed, past, occupied, available };
    }),
  })),
);
const { preview, begin, move, finish, cancel } = useSlotSelection(
  box,
  tracks,
  emit,
);
const hasPast = computed(() =>
  tracks.value.some((c) => c.cells.some((s) => s.past)),
);
const hasClosed = computed(() =>
  tracks.value.some((c) => c.cells.some((s) => s.closed)),
);
const minutes = computed(() => Math.floor(now.value / 60000) % 1440);
const line = computed(
  () =>
    columns.value.some((c) => c.date === today()) &&
    slots.value[0] <= minutes.value &&
    slots.value.at(-1) + 30 > minutes.value,
);
const top = (t) => (t - hours.value[0]) / 60 + "em";
function centerToday() {
  const el = box.value;
  if (!el) return;
  const marker = el.querySelector(".timeline");
  if (!marker) return;
  const y =
    marker.getBoundingClientRect().top -
    el.getBoundingClientRect().top +
    el.scrollTop;
  el.scrollTop = y - Math.max(100, el.clientHeight * 0.4);
  if (props.week) {
    const track = marker.parentElement;
    el.scrollLeft = track.offsetLeft - (el.clientWidth - track.offsetWidth) / 2;
  }
}
defineExpose({ centerToday });
onMounted(centerToday);
watch(
  () =>
    [props.date, props.week, props.rooms.map((r) => r.id).join(",")].join(":"),
  async () => {
    await nextTick();
    if (box.value) box.value.scrollTo(0, 0);
    centerToday();
  },
);
</script>
<template>
  <div
    ref="box"
    class="timetable"
    tabindex="0"
    :class="{
      selecting: preview,
      moving: preview?.id && !preview.resizing,
      invalid: preview?.error,
    }"
    :inert="saving"
    :aria-busy="saving"
    @pointermove="move"
    @pointerup="finish"
    @lostpointercapture.self="cancel"
    @pointercancel.self="cancel"
  >
    <div class="matrix" :style="{ '--n': columns.length }">
      <div class="head corner"><Clock3 :size="18" /></div>
      <div
        v-for="c in columns"
        :key="c.r.id + c.date"
        class="head"
        :class="'tone' + c.r.color"
      >
        <template v-if="week"
          ><b :class="{ purple: c.date === today() }"
            >{{ days[dow(c.date)] }},
            {{ pretty(c.date, { month: "short", day: "numeric" }) }}</b
          ><small>{{
            c.h.end ? clock(c.h.start) + " – " + clock(c.h.end) : "Выходной"
          }}</small></template
        >
        <template v-else
          ><span class="hall-name"
            ><component :is="icons[c.r.color]" :size="19" /><b>{{
              c.r.name
            }}</b></span
          ><small>{{ c.r.area }} м² · {{ rub(c.r.rate) }}/ч</small></template
        >
      </div>
      <div class="axis">
        <span
          v-for="t in hours"
          :key="t"
          :class="{ covered: line && Math.abs(t - minutes) < 13 }"
          >{{ clock(t) }}</span
        >
        <time
          v-if="line"
          class="now-time"
          :style="{
            top: (((minutes - hours[0]) / 60) * 100) / hours.length + '%',
          }"
          >{{ clock(minutes) }}</time
        >
      </div>
      <div
        class="track"
        v-for="c in tracks"
        :key="'g' + c.r.id + c.date"
        :class="'tone' + c.r.color"
      >
        <button
          class="slot"
          v-for="{ t, closed, past, occupied, available } in c.cells"
          :key="t"
          :aria-label="c.r.name + ' ' + c.date + ' ' + clock(t)"
          :aria-description="
            past ? 'Время прошло' : closed ? 'Зал закрыт' : undefined
          "
          :class="{ closed, past }"
          :disabled="!available"
          @pointerdown="begin($event, c, t)"
          @click="emit('add', { room: c.r.id, date: c.date, start: t })"
        >
          <span v-if="past && !occupied"
            ><Clock3 :size="14" />Время прошло</span
          >
          <span v-else-if="available"><Plus :size="15" />{{ clock(t) }}</span>
        </button>
        <div
          v-if="preview?.room === c.r.id && preview.date === c.date"
          class="slot-preview"
          :class="{ blocked: preview.error }"
          :style="{
            top: top(Math.max(slots[0], preview.start)),
            height:
              (Math.min(slots.at(-1) + 30, preview.start + preview.length) -
                Math.max(slots[0], preview.start)) /
                60 +
              'em',
          }"
        >
          <div>
            <b
              v-if="
                preview.start >= 0 && preview.start + preview.length <= 1440
              "
              >{{ clock(preview.start) }} –
              {{ clock(preview.start + preview.length) }}</b
            >
            <span>{{ preview.error || duration(preview.length) }}</span>
          </div>
        </div>
        <button
          v-for="b in c.events"
          :key="b.id"
          :style="{
            top: top(b.start),
            height: 'calc(' + (b.end - b.start) / 60 + 'em - 6px)',
          }"
          :class="[
            'event',
            { tiny: b.end - b.start === 30, source: preview?.id === b.id },
          ]"
          @pointerdown="begin($event, c, b.start, b)"
          @click="emit('open', b)"
          :title="
            b.name +
            ' • ' +
            (b.status === 'paid' ? 'Оплачено' : 'Ожидает оплаты') +
            ' · Перетащите бронь или потяните за край'
          "
        >
          <span
            class="resize-handle"
            data-edge="start"
            title="Изменить начало"
            aria-hidden="true"
          ></span>
          <span class="stamp">{{ clock(b.start) }} – {{ clock(b.end) }}</span>
          <strong>{{ b.name }}</strong>
          <span class="cost"
            ><component
              :is="b.status === 'paid' ? CircleCheck : Clock4"
              :size="14"
              :aria-label="b.status === 'paid' ? 'Оплачено' : 'Ожидает оплаты'"
            />{{ rub(b.amount / 100) }}</span
          >
          <span
            class="resize-handle"
            data-edge="end"
            title="Изменить окончание"
            aria-hidden="true"
          ></span>
        </button>
        <div
          v-if="line && c.date === today()"
          class="timeline"
          :style="{ top: top(minutes) }"
        ></div>
      </div>
    </div>
  </div>
  <div
    v-if="hasPast || hasClosed || !suspended || list.length"
    class="schedule-key"
  >
    <span v-if="hasPast"><i class="past"></i>Время прошло</span>
    <span v-if="hasClosed"><i class="closed"></i>Зал закрыт</span>
    <span v-if="!suspended"><i></i>Свободно</span>
    <span v-if="!suspended" class="drag-hint"
      ><MousePointer2 :size="14" />Выделите интервал мышью</span
    >
    <span v-if="list.length" class="drag-hint"
      ><Move :size="14" />Перетащите бронь или потяните за край</span
    >
  </div>
</template>
