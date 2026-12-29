import { onUnmounted, ref, watch } from "vue";
import { base } from "./ui";

// An event only invalidates a snapshot. All reads still go through the normal
// calendar endpoint with the current filters and access checks.
export function useCalendarUpdates(business, refresh) {
  const connected = ref(false);
  const visible = ref(!document.hidden);
  function visibility() {
    visible.value = !document.hidden;
  }
  document.addEventListener("visibilitychange", visibility);
  onUnmounted(() =>
    document.removeEventListener("visibilitychange", visibility),
  );
  watch(
    [business, visible],
    ([id, shown], _, cleanup) => {
      connected.value = false;
      if (!id || !shown) return;
      let pending,
        stopped = false,
        running = false,
        dirty = false;
      async function flush() {
        pending = undefined;
        if (stopped || running) return;
        running = true;
        dirty = false;
        try {
          await refresh();
        } finally {
          running = false;
          if (dirty && !stopped) invalidate();
        }
      }
      function invalidate() {
        dirty = true;
        if (!running && !pending) pending = setTimeout(flush, 80);
      }
      let stream;
      function connect() {
        if (!window.EventSource || stopped) return;
        stream = new EventSource("/api/" + base(id) + "/changes");
        stream.onmessage = () => {
          if (stopped) return;
          connected.value = true;
          invalidate();
        };
        stream.onerror = () => {
          if (!stopped) connected.value = false;
        };
      }
      connect();
      if (!stream) invalidate();
      // Keep calendars usable behind proxies that block or buffer SSE.
      let ticks = 0;
      const fallback = setInterval(() => {
        // HTTP errors can permanently close an EventSource. For transient
        // disconnects in CONNECTING state the browser retries on its own.
        if (stream?.readyState === 2) connect();
        if (!connected.value || ++ticks >= 12) {
          ticks = 0;
          invalidate();
        }
      }, 5000);
      cleanup(() => {
        stopped = true;
        stream?.close();
        clearInterval(fallback);
        clearTimeout(pending);
      });
    },
    { immediate: true },
  );
  return connected;
}
