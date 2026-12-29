<script setup>
import { ref, onMounted, computed } from "vue";
import { Plus, Trash2, X } from "lucide-vue-next";
import { api, base } from "./ui";
const props = defineProps({ biz: String, value: Object, types: Object });
const emit = defineEmits(["close", "saved"]);
const modal = ref(),
  error = ref(""),
  busy = ref(false);
const source = props.value;
const fields = ref(
  source
    ? {
        ...source,
        events: [...source.events],
        headers: source.headers.map((name) => ({
          name,
          value: "",
          stored: name,
        })),
      }
    : {
        name: "",
        url: "",
        events: Object.keys(props.types),
        enabled: true,
        headers: [],
        retries: 3,
        delay: 5,
      },
);
const changed = computed(
  () => source && source.url !== fields.value.url.trim(),
);
const stored = (h) => h.stored && h.stored === h.name && !changed.value;
onMounted(() => modal.value.showModal());
async function save() {
  if (busy.value) return;
  const { id, ...v } = fields.value;
  if (!v.events.length) {
    error.value = "Выберите хотя бы одно событие";
    return;
  }
  if (
    new Set(v.headers.map((h) => h.name.trim().toLowerCase())).size !==
    v.headers.length
  ) {
    error.value = "Имена заголовков должны быть уникальными";
    return;
  }
  v.headers = Object.fromEntries(
    v.headers.map((h) => [h.name.trim(), h.value]),
  );
  busy.value = true;
  try {
    await api(
      base(props.biz) + "/hooks" + (id ? "/" + id : ""),
      v,
      id ? "PUT" : "POST",
    );
    emit("saved");
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <dialog
    class="dialog editor"
    ref="modal"
    aria-labelledby="hook-title"
    @cancel.prevent="emit('close')"
  >
    <form class="stack" @submit.prevent="save">
      <div class="spread">
        <h2 id="hook-title">
          {{ source ? "Настроить вебхук" : "Новый вебхук" }}
        </h2>
        <button
          class="icon"
          type="button"
          aria-label="Закрыть"
          @click="emit('close')"
        >
          <X />
        </button>
      </div>
      <label
        >Название<input
          v-model.trim="fields.name"
          maxlength="80"
          placeholder="Например, CRM студии"
          required
      /></label>
      <label
        >URL получателя<input
          v-model.trim="fields.url"
          type="url"
          required
          maxlength="2048"
          placeholder="https://example.com/events"
          autocomplete="off"
      /></label>
      <small
        >Сервер отправляет POST с JSON. Используйте HTTPS. Секреты указывайте в
        заголовках.</small
      >
      <div class="stack tight">
        <div class="spread">
          <b>Заголовки авторизации</b
          ><button
            class="link"
            type="button"
            v-if="fields.headers.length < 10"
            @click="
              fields.headers.push({
                name: fields.headers.length ? '' : 'Authorization',
                value: '',
              })
            "
          >
            <Plus :size="15" />Заголовок
          </button>
        </div>
        <small v-if="!fields.headers.length">Без авторизации</small>
        <div v-for="(h, i) in fields.headers" :key="i" class="header-fields">
          <input
            v-model="h.name"
            aria-label="Имя заголовка"
            required
            maxlength="64"
            placeholder="X-API-Key"
            autocomplete="off"
          />
          <input
            v-model="h.value"
            aria-label="Значение заголовка"
            type="password"
            :placeholder="
              stored(h)
                ? 'Сохранено ••••••'
                : h.name === 'Authorization'
                  ? 'Bearer …'
                  : 'Значение'
            "
            :required="!stored(h)"
            maxlength="4096"
            autocomplete="new-password"
          />
          <button
            type="button"
            class="icon"
            @click="fields.headers.splice(i, 1)"
            aria-label="Удалить заголовок"
          >
            <Trash2 />
          </button>
        </div>
        <small v-if="fields.headers.length">{{
          changed
            ? "Для нового адреса введите значения заголовков заново."
            : "Например, Authorization со значением Bearer и токеном через пробел."
        }}</small>
      </div>
      <div class="stack tight">
        <b>События бронирования</b>
        <div class="row wrap">
          <label class="row" v-for="(label, k) in types" :key="k"
            ><input type="checkbox" v-model="fields.events" :value="k" />{{
              label
            }}</label
          >
        </div>
      </div>
      <div class="stack tight">
        <div class="pair">
          <label
            >Повторы после ошибки<input
              type="number"
              v-model="fields.retries"
              min="0"
              max="10"
              required
          /></label>
          <label
            >Первая пауза, сек.<input
              type="number"
              v-model="fields.delay"
              min="1"
              max="3600"
              required
          /></label>
        </div>
        <small
          >От 0 до 10 повторов. Пауза от 1 до 3600 секунд, затем удваивается до
          предела. При нуле повторов доступна ручная отправка.</small
        >
      </div>
      <label class="row"
        ><input type="checkbox" v-model="fields.enabled" />Вебхук включён</label
      >
      <small v-if="source"
        >Сохранённые настройки применятся и к ожидающим отправки событиям. При
        отключении очередь приостановится, новые события в неё не
        попадут.</small
      >
      <p role="alert" v-if="error" class="error">{{ error }}</p>
      <button class="primary" :disabled="busy">
        {{ source ? "Сохранить изменения" : "Создать вебхук" }}
      </button>
    </form>
  </dialog>
</template>
<style scoped>
.editor {
  position: fixed;
  inset: 0;
  margin: auto;
  border: 0;
  color: var(--ink);
  width: min(540px, 95vw);
  padding: 22px 26px;
}
.editor::backdrop {
  background: #17153161;
}
.editor form {
  gap: 14px;
}
.header-fields {
  display: grid;
  grid-template-columns: 0.85fr 1.15fr 32px;
  gap: 7px;
  align-items: center;
}
label.row {
  gap: 6px;
  cursor: pointer;
}
@media (max-width: 540px) {
  .editor {
    padding: 18px;
  }
  .editor .pair {
    align-items: flex-end;
  }
  .header-fields {
    grid-template-columns: 1fr 30px;
  }
  .header-fields input + input {
    grid-column: 1;
  }
  .header-fields button {
    grid-area: 1/2;
  }
}
</style>
