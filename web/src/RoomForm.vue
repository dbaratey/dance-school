<script setup>
import { ref } from "vue";
import { Plus, Trash2, ArrowRight } from "lucide-vue-next";
import { days, intervals, clock, duration, icons, api, base } from "./ui";
const props = defineProps({
  biz: String,
  value: Object,
  tab: String,
  index: Number,
});
const emit = defineEmits(["done"]);
const r = ref(
  props.value
    ? JSON.parse(JSON.stringify(props.value))
    : {
        name: "",
        rate: 1000,
        area: 50,
        color: props.index % 8,
        week: days.map(() => ({ start: 480, end: 1380 })),
        rules: [],
      },
);
const error = ref(""),
  busy = ref(false),
  tab = ref(props.tab);
async function save() {
  if (busy.value) return;
  const v = r.value;
  if (!v.name.trim() || !v.rate || !v.area) {
    tab.value = "room";
    error.value = "Укажите название, площадь и ставку";
    return;
  }
  busy.value = true;
  try {
    await api(
      base(props.biz) + "/rooms" + (v.id ? "/" + v.id : ""),
      v,
      v.id ? "PUT" : "POST",
    );
    emit("done", v.id ? "Изменения сохранены" : "Зал добавлен");
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
function toggle(i) {
  r.value.week[i] = r.value.week[i].end
    ? { start: 0, end: 0 }
    : { start: 480, end: 1380 };
}
</script>
<template>
  <form @submit.prevent="save" class="stack">
    <h2>{{ r.id ? r.name : "Новый зал" }}</h2>
    <div class="seg full">
      <button
        type="button"
        :class="{ active: tab === 'room' }"
        @click="tab = 'room'"
      >
        Зал и расписание</button
      ><button
        type="button"
        :class="{ active: tab === 'rate' }"
        @click="tab = 'rate'"
      >
        Тарифы
      </button>
    </div>
    <template v-if="tab === 'room'">
      <label
        >Название<input
          v-model="r.name"
          placeholder="Например, Лофт"
          required
          maxlength="80"
      /></label>
      <div class="pair">
        <label
          >Площадь, м²<input
            type="number"
            v-model="r.area"
            min="1"
            required /></label
        ><label
          >Базовая цена, ₽/ч<input
            type="number"
            v-model="r.rate"
            min="1"
            required
        /></label>
      </div>
      <div class="row swatches">
        <button
          v-for="(ic, i) in icons"
          :key="i"
          :class="['symbol', 'tone' + i, { chosen: i === r.color }]"
          type="button"
          :aria-label="'Цвет ' + (i + 1)"
          @click="r.color = i"
        >
          <component :is="ic" />
        </button>
      </div>
      <div class="spread">
        <b>Рабочее время</b
        ><button
          type="button"
          class="link"
          @click="r.week = r.week.map(() => ({ ...r.week[0] }))"
        >
          Как в пн для всех
        </button>
      </div>
      <div class="hours">
        <div class="row" v-for="(h, i) in r.week" :key="i">
          <label class="row"
            ><input type="checkbox" :checked="!!h.end" @change="toggle(i)" />{{
              days[i]
            }}</label
          >
          <template v-if="h.end"
            ><select v-model="h.start">
              <option v-for="t in intervals.slice(0, -1)" :key="t" :value="t">
                {{ clock(t) }}
              </option></select
            ><ArrowRight :size="15" /><select v-model="h.end">
              <option v-for="t in intervals.slice(1)" :key="t" :value="t">
                {{ clock(t) }}
              </option>
            </select></template
          ><small v-else>Выходной</small>
        </div>
      </div>
    </template>
    <template v-else>
      <label
        >Базовая цена, ₽/ч<input
          type="number"
          min="1"
          required
          v-model="r.rate"
      /></label>
      <p>
        Правила действуют в выбранные часы. Учитывается длительность всей брони.
        При совпадении действует правило с бо́льшим минимумом, при равном —
        последнее.
      </p>
      <div v-for="(a, i) in r.rules" :key="i" class="inset stack">
        <div class="spread">
          <b>Правило {{ i + 1 }}</b
          ><button
            class="icon"
            type="button"
            @click="r.rules.splice(i, 1)"
            aria-label="Удалить правило"
          >
            <Trash2 />
          </button>
        </div>
        <div class="row weekdays">
          <button
            v-for="(d, j) in days"
            :key="d"
            type="button"
            :class="{ on: a.mask & (1 << j) }"
            @click="a.mask ^= 1 << j"
          >
            {{ d }}
          </button>
        </div>
        <div class="pair">
          <label
            >Начало<select v-model="a.start">
              <option v-for="t in intervals.slice(0, -1)" :key="t" :value="t">
                {{ clock(t) }}
              </option>
            </select></label
          ><label
            >Конец<select v-model="a.end">
              <option v-for="t in intervals.slice(1)" :key="t" :value="t">
                {{ clock(t) }}
              </option>
            </select></label
          >
        </div>
        <div class="pair">
          <label
            >Бронь от<select v-model="a.min">
              <option v-for="t in intervals.slice(1)" :key="t" :value="t">
                {{ duration(t) }}
              </option>
            </select></label
          ><label
            >Цена, ₽/ч<input type="number" min="1" v-model="a.rate" required
          /></label>
        </div>
      </div>
      <button
        type="button"
        @click="
          r.rules.push({
            mask: 127,
            min: 30,
            rate: r.rate,
            start: 480,
            end: 1380,
          })
        "
      >
        <Plus />Добавить правило
      </button>
    </template>
    <p class="error" v-if="error">{{ error }}</p>
    <button class="primary" :disabled="busy">Сохранить</button>
  </form>
</template>
