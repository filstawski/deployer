// Keeps a status page current. It polls the gateway while the preview is being
// prepared, and changes the page in place when the state changes: page.css turns
// one state's emblem into the next, and this script moves the text. Once the
// preview is ready, the page reloads its own URL, path and query included, and
// the app answers.
(() => {
  const root = document.documentElement;
  const find = (selector) => document.querySelector(selector);
  const spring = (name) => getComputedStyle(root).getPropertyValue(`--${name}`);
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));
  let state = root.dataset.state;
  let busy = state === "building" || state === "starting";
  let delay = 2000;
  let timer;
  let checking = false;
  let turning = false;

  // Text. What is still there glides to its new place, what is new fades in and
  // rises, and what is gone fades out where it was.
  function move(element, x, y, wait = 0) {
    if (still.matches) return;
    element.animate({ translate: [`${x}px ${y}px`, "0 0"] }, { id: "move", duration: 350, delay: wait, fill: "backwards", easing: spring("glide") });
  }
  function fade(element, from, wait = 0) {
    element.animate({ opacity: [from, 1] }, { duration: 200, delay: wait, fill: "backwards", easing: "ease-out" });
  }
  function enter(element, wait = 0) {
    fade(element, 0, wait);
    move(element, 0, 12, wait);
  }
  function glide(element, from) {
    // Measure where the element belongs, not where an unfinished move has it.
    for (const animation of element.getAnimations()) if (animation.id === "move") animation.cancel();
    const to = element.getBoundingClientRect();
    const [x, y] = [from.left - to.left, from.top - to.top];
    if (Math.abs(x) > 0.5 || Math.abs(y) > 0.5) move(element, x, y);
  }
  function leave(text, { box, opacity }, like) {
    if (!text.trim()) return;
    const copy = document.createElement("span");
    const { font, letterSpacing, color } = getComputedStyle(like);
    copy.className = "leaving";
    copy.ariaHidden = "true";
    copy.textContent = text;
    Object.assign(copy.style, { font, letterSpacing, color, left: `${box.left}px`, top: `${box.top}px`, width: `${Math.ceil(box.width) + 1}px` });
    document.body.append(copy);
    copy.animate({ opacity: [opacity, 0] }, { duration: 120, easing: "ease-out", fill: "forwards" }).finished.then(() => copy.remove());
  }
  const place = (element) => ({ box: element.getBoundingClientRect(), opacity: getComputedStyle(element).opacity });

  // rewrite changes the text of the page. A part without a new text keeps it.
  function rewrite({ title, message, note = "" }) {
    const heading = find("h1");
    const words = new Map([...heading.children].map((span) => [span.textContent, place(span)]));
    const parts = [[find(".message"), message], [find(".check .note"), note]].map(([element, text]) =>
      ({ element, text, was: element.textContent, old: place(element) }));
    const below = [find(".check .button"), find("footer")].map((element) => [element, element.getBoundingClientRect()]);

    if (title && title !== heading.textContent) {
      heading.replaceChildren(...title.split(" ").flatMap((word, i) => {
        const span = document.createElement("span");
        span.textContent = word;
        return i ? [" ", span] : [span];
      }));
    }
    for (const { element, text } of parts) if (text !== undefined) element.textContent = text;

    let fresh = 0;
    for (const span of heading.children) {
      const from = words.get(span.textContent);
      words.delete(span.textContent);
      if (from) {
        glide(span, from.box);
        if (from.opacity < 1) fade(span, from.opacity);
      } else enter(span, 40 + 40 * fresh++);
    }
    for (const [word, from] of words) leave(word, from, heading);
    for (const { element, text, was, old } of parts) {
      if (text === undefined || text === was) glide(element, old.box);
      else {
        leave(was, old, element);
        enter(element, 60);
      }
    }
    for (const [element, box] of below) glide(element, box);
  }

  // Loops gain and lose speed, so the spinning dot coasts to a stop instead of
  // freezing, and every state change starts from where things are.
  // The ring and the commits always run together, so that they stay in step.
  let ramp;
  function run(on) {
    const loops = [...document.querySelectorAll(".turn, .commits")].flatMap((part) => part.getAnimations()).filter((animation) => animation instanceof CSSAnimation);
    if (!loops.length) return;
    const [{ playState, playbackRate, currentTime }] = loops;
    const from = playState === "running" ? playbackRate : 0;
    const start = performance.now();
    for (const loop of loops) {
      loop.playbackRate = from;
      loop.play();
      loop.currentTime = currentTime;
    }
    const step = (now) => {
      const part = Math.min(Math.max(now - start, 0) / 600, 1);
      for (const loop of loops) loop.playbackRate = from + ((on ? 1 : 0) - from) * part;
      if (part < 1) ramp = requestAnimationFrame(step);
      else if (!on) for (const loop of loops) loop.pause();
    };
    cancelAnimationFrame(ramp);
    ramp = requestAnimationFrame(step);
  }

  function show(next) {
    busy = next.busy;
    run(busy);
    root.classList.add("changed");
    root.dataset.state = state = next.state;
    document.title = next.title;
    find("link[rel=icon]").href = next.favicon;
    rewrite(next);
  }

  // open lets the dot grow until it covers the screen, first in green, then in
  // the browser's own background color, and loads the app behind it.
  async function open(next) {
    if (state !== "unreachable" && !still.matches && !document.hidden) {
      show(next);
      await pause(650);
      const dot = find(".ring").getBoundingClientRect();
      const center = `${dot.x + dot.width / 2}px ${dot.y + dot.height / 2}px`;
      for (const [color, wait] of [["var(--live)", 0], ["Canvas", 150]]) {
        const wipe = document.createElement("div");
        wipe.className = "wipe";
        wipe.style.background = color;
        document.body.append(wipe);
        wipe.animate({ clipPath: [`circle(0 at ${center})`, `circle(150vmax at ${center})`] },
          { duration: 700, delay: wait, fill: "both", easing: "cubic-bezier(.6, 0, .2, 1)" });
      }
      await pause(650);
    }
    location.reload();
  }

  async function check() {
    if (checking) return;
    checking = true;
    clearTimeout(timer);
    let next;
    try {
      next = await (await fetch("/_deployer/status", { cache: "no-store" })).json();
    } catch {
      // The server can't be reached. Try again later.
    }
    if (next?.ready) return open(next);
    if (next && next.state !== state) show(next);
    checking = false;
    if (busy) {
      timer = setTimeout(check, delay);
      delay = Math.min(delay * 1.3, 15000);
    }
    return next;
  }

  // The button's icon makes whole turns while a check runs, and at least one, so
  // a fast answer doesn't flash.
  find(".check .button").addEventListener("click", async (event) => {
    event.preventDefault();
    if (checking || turning) return;
    turning = true;
    const before = state;
    const icon = find(".check .button svg");
    if (find(".check .note").textContent) rewrite({});
    let answered = false;
    const answer = check().finally(() => { answered = true; });
    do {
      if (still.matches) await pause(600);
      else await icon.animate({ rotate: ["0deg", "360deg"] }, { duration: 700, easing: "cubic-bezier(.4, 0, .2, 1)" }).finished;
    } while (!answered);
    turning = false;
    const next = await answer;
    if (!next) rewrite({ note: "Couldn't check. Try again soon." });
    else if (next.state === before && state === before) rewrite({ note: busy ? "Not ready yet." : "No change yet." });
  });
  document.addEventListener("visibilitychange", () => { if (!document.hidden) check(); });
  if (busy) timer = setTimeout(check, delay);
})();
