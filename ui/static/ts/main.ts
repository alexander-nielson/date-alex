import { initRavenStage } from "./raven";
import { initShareHelpers } from "./share";

document.documentElement.dataset.jsReady = "true";

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", () => {
    initRavenStage();
    initShareHelpers();
  });
} else {
  initRavenStage();
  initShareHelpers();
}
