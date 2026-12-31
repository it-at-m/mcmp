import { onUnmounted, ref } from "vue";

import { AUTO_REFRESH_INTERVAL_MS } from "@/constants";

export type AutoRefreshCallback = () => void | Promise<void>;

export interface UseAutoRefreshOptions {
  /** Poll interval in milliseconds. Defaults to AUTO_REFRESH_INTERVAL_MS. */
  intervalMs?: number;
  /** Skip ticks while the browser tab is hidden. Defaults to true. */
  skipWhenHidden?: boolean;
  /** Run the callback once when the tab becomes visible again. Defaults to true. */
  refreshOnVisible?: boolean;
}

/**
 * Runs a callback on a fixed interval.
 *
 * While the browser tab is hidden the interval keeps ticking, but the callback
 * is skipped so no requests pile up in the background. When the tab becomes
 * visible again the callback runs once immediately, so the view is up to date
 * without waiting for the next tick. Everything is cleaned up on unmount.
 */
export function useAutoRefresh(
  callback: AutoRefreshCallback,
  options: UseAutoRefreshOptions = {}
) {
  const {
    intervalMs = AUTO_REFRESH_INTERVAL_MS,
    skipWhenHidden = true,
    refreshOnVisible = true,
  } = options;

  const intervalId = ref<ReturnType<typeof setInterval> | null>(null);

  function isPageVisible(): boolean {
    return document.visibilityState === "visible";
  }

  function tick() {
    if (skipWhenHidden && !isPageVisible()) return;
    void callback();
  }

  function handleVisibilityChange() {
    if (intervalId.value === null) return;
    if (!isPageVisible() || !refreshOnVisible) return;
    void callback();
  }

  function stop() {
    if (intervalId.value !== null) {
      clearInterval(intervalId.value);
      intervalId.value = null;
    }
    document.removeEventListener("visibilitychange", handleVisibilityChange);
  }

  function start() {
    stop();
    intervalId.value = setInterval(tick, intervalMs);
    if (skipWhenHidden && refreshOnVisible) {
      document.addEventListener("visibilitychange", handleVisibilityChange);
    }
  }

  onUnmounted(stop);

  return { start, stop };
}
