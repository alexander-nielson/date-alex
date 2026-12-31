import { initRavenStage } from "./raven";
import { initScrollChat } from "./scroll";
import { initShareHelpers } from "./share";

document.documentElement.dataset.jsReady = "true";

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", () => {
    initRavenStage();
    initScrollChat();
    initShareHelpers();
  });
} else {
  initRavenStage();
  initScrollChat();
  initShareHelpers();
}
