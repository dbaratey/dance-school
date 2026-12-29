<script setup>
import { MapPin, Phone } from "lucide-vue-next";
import { tel } from "./ui";
defineProps({ address: String, phone: String });
</script>

<template>
  <div class="studio-contacts" v-if="address || phone">
    <span v-if="address"><MapPin :size="17" />{{ address }}</span>
    <a v-if="phone" :href="'tel:' + phone"
      ><Phone :size="16" />{{ tel(phone) }}</a
    >
  </div>
</template>

<style scoped>
.studio-contacts {
  display: flex;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 10px 24px;
  margin: 6px 0;
  color: #51586e;
  line-height: 1.55;
}
.studio-contacts > * {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  min-width: 0;
  overflow-wrap: anywhere;
}
svg {
  margin-top: 3px;
  color: var(--purple);
}
a {
  color: #5940d9;
  font-weight: 600;
  white-space: nowrap;
}
a:hover {
  text-decoration: underline;
}
</style>
