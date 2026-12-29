import type { ObjectDirective } from "vue";

type State = () => unknown;
const states = new WeakMap<HTMLDialogElement, State>();
const controllers = new WeakMap<HTMLDialogElement, AbortController>();

export const dismiss: ObjectDirective<HTMLDialogElement, State> = {
  updated(el, binding) {
    states.set(el, binding.value);
  },
  mounted(el, binding) {
    states.set(el, binding.value);
    const controller = new AbortController();
    controllers.set(el, controller);
    const { signal } = controller;

    const snapshot = () => JSON.stringify(states.get(el)?.());
    let original: string,
      outside = false,
      approved = false;
    el.addEventListener(
      "beforetoggle",
      () => {
        if (!el.open) {
          original = snapshot();
          approved = false;
          outside = false;
        }
      },
      { signal },
    );
    const backdrop = (e: MouseEvent) => {
      const r = el.getBoundingClientRect();
      return (
        e.target === el &&
        (e.clientX < r.left ||
          e.clientX > r.right ||
          e.clientY < r.top ||
          e.clientY > r.bottom)
      );
    };
    el.addEventListener(
      "pointerdown",
      (e) => {
        outside = backdrop(e);
      },
      { signal },
    );
    el.addEventListener(
      "click",
      (e) => {
        if (outside && backdrop(e)) el.requestClose();
        outside = false;
      },
      { signal },
    );
    el.addEventListener(
      "cancel",
      (e) => {
        if (approved) return;
        if (el.querySelector("form .bar:last-child button:disabled")) {
          e.preventDefault();
          e.stopImmediatePropagation();
          return;
        }
        if (original === snapshot()) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        const check =
          document.querySelector<HTMLDialogElement>("#discard-dialog");
        if (!check || check.open) return;
        const cleanupCheck = () => {
          check.onsubmit = null;
        };
        check.addEventListener("close", cleanupCheck, { once: true });
        check.onsubmit = (event) => {
          event.preventDefault();
          cleanupCheck();
          check.close();
          if (
            (event.submitter as HTMLButtonElement)?.value === "discard" &&
            el.open
          ) {
            approved = true;
            el.requestClose();
            approved = false;
          }
        };
        check.showModal();
      },
      { capture: true, signal },
    );
  },
  unmounted(el) {
    controllers.get(el)?.abort();
    controllers.delete(el);
    states.delete(el);
  },
};
