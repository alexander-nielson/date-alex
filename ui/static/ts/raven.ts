// Wax seal stamp, scroll roll-up, and raven flight controller.
// Triggered automatically for every [data-seal-stage] when Datastar sets data-seal-state="sealed".

export function initRavenStage(): void {
  const stages = document.querySelectorAll<HTMLElement>("[data-seal-stage]");
  if (stages.length === 0) return;

  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  for (const stage of stages) {
    let animated = false;
    const confirmSlotID = stage.getAttribute("data-seal-confirm-slot");

    const revealConfirmation = () => {
      if (confirmSlotID) {
        const slot = document.getElementById(confirmSlotID);
        if (slot) {
          slot.classList.remove("poem-reveal-pending");
          const pending = slot.querySelectorAll(".poem-reveal-pending");
          for (const el of pending) {
            el.classList.remove("poem-reveal-pending");
          }
        }
      }
      stage.setAttribute("data-seal-revealed", "true");
      const editor = stage.querySelector<HTMLElement>(".seal-editor-wrap");
      if (editor) {
        editor.style.display = "none";
      }
      const target = (confirmSlotID ? document.getElementById(confirmSlotID) : null) ?? stage;
      target.scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth", block: "center" });
    };

    const handleStateChange = () => {
      const state = stage.getAttribute("data-seal-state");
      if (state !== "sealed" || animated) return;
      animated = true;

      if (reducedMotion) {
        revealConfirmation();
        return;
      }

      // Allow scroll roll-up, wax stamp, and flapping raven soar (~2.15s) before opening confirmation scroll.
      window.setTimeout(() => {
        revealConfirmation();
      }, 2150);
    };

    const observer = new MutationObserver((mutations) => {
      for (const m of mutations) {
        if (m.type === "attributes" && m.attributeName === "data-seal-state") {
          handleStateChange();
        }
      }
    });

    observer.observe(stage, { attributes: true });
    handleStateChange();
  }
}
