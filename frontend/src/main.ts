import { createApp } from "vue";
import { createPinia } from "pinia";

import App from "./App.vue";
import router from "./router";
import { t } from "./i18n";
import { initLocale } from "./lib/i18n";
import { logClientError } from "./services/vault";
import "./styles/app.css";
import "./lib/fireworks-2027";

initLocale();

const reportClientError = (message: string, stack = "", source = "frontend") => {
  void logClientError({ message, stack, source });
};

window.addEventListener("error", (event) => {
  reportClientError(event.message || "Uncaught error", event.error?.stack || "", "window.error");
});
window.addEventListener("unhandledrejection", (event) => {
  const reason = event.reason;
  reportClientError(
    reason instanceof Error ? reason.message : String(reason ?? "Unhandled rejection"),
    reason instanceof Error ? reason.stack || "" : "",
    "unhandledrejection",
  );
});

const app = createApp(App);
app.config.globalProperties.$t = t;
app.config.errorHandler = (error, _instance, info) => {
  reportClientError(
    error instanceof Error ? error.message : String(error),
    error instanceof Error ? error.stack || "" : "",
    `vue:${info}`,
  );
};
app.use(createPinia()).use(router).mount("#app");
