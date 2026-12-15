// Renders the page from manifest.json (written by scripts/capture-screenshots.zsh)
// and catalog.json (`wentsketchy catalog --format json`), both published next to it.
(async function () {
  const $ = (id) => document.getElementById(id);
  const el = (tag, props = {}, children = []) => {
    const node = Object.assign(document.createElement(tag), props);
    node.append(...children);
    return node;
  };

  // ── colors: SketchyBar's 0xAARRGGBB, blended over what sits behind it ────
  const argb = (value) => {
    const hex = value.replace(/^0x/, "");
    const [a, r, g, b] = [0, 2, 4, 6].map((i) => parseInt(hex.slice(i, i + 2), 16));
    return { a: a / 255, rgb: [r, g, b] };
  };
  const over = (color, behind) => color.rgb.map((c, i) => Math.round(c * color.a + behind[i] * (1 - color.a)));
  const mix = (a, b, t) => a.map((c, i) => Math.round(c * (1 - t) + b[i] * t));
  const rgb = (c) => `rgb(${c.join(" ")})`;
  const luminance = (c) => {
    const [r, g, b] = c.map((v) => {
      const s = v / 255;
      return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const swatchColor = (value) => {
    const { a, rgb: c } = argb(value);
    return `rgb(${c.join(" ")} / ${a.toFixed(2)})`;
  };

  // The page wears the selected theme. Translucent themes (glass, default) are
  // drawn over the black desktop, so blend them the same way here.
  const wear = (theme) => {
    const ground = over(argb(theme.background), [0, 0, 0]);
    const ink = over(argb(theme.foreground), ground);
    const solid = (value, fallback) => {
      const color = argb(value);
      return color.a > 0.9 ? over(color, ground) : mix(ground, ink, fallback);
    };
    const tokens = {
      "--ground": rgb(ground),
      "--raised": rgb(solid(theme.surface, 0.1)),
      "--rule": rgb(solid(theme.border, 0.22)),
      "--ink": rgb(ink),
      "--accent": rgb(over(argb(theme.accent), ground)),
    };
    for (const [name, value] of Object.entries(tokens)) document.documentElement.style.setProperty(name, value);
    document.documentElement.dataset.scheme = luminance(ground) > 0.4 ? "light" : "dark";
    document.querySelector('meta[name="theme-color"]').content = rgb(ground);
  };

  // ── install command ──────────────────────────────────────────────────────
  $("copy").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText($("install-command").textContent);
      $("copy").textContent = "Copied";
    } catch {
      getSelection().selectAllChildren($("install-command"));
      $("copy").textContent = "Press ⌘C";
    }
    setTimeout(() => ($("copy").textContent = "Copy command"), 1800);
  });

  // ── data ─────────────────────────────────────────────────────────────────
  let manifest, catalog;
  try {
    [manifest, catalog] = await Promise.all(
      ["manifest.json", "catalog.json"].map((file) =>
        fetch(file).then((response) => {
          if (!response.ok) throw new Error(`${file}: ${response.status}`);
          return response.json();
        })
      )
    );
  } catch (error) {
    $("screen-empty").hidden = false;
    $("screen-empty").textContent = "No screenshots here: the Pages workflow captures them on a fresh Mac and publishes them with this page.";
    console.warn(error);
    return;
  }

  const captured = new Date(manifest.generated).toLocaleDateString("en", { day: "numeric", month: "long", year: "numeric" });
  const version = manifest.version && manifest.version !== "dev" ? ` (${manifest.version})` : "";
  $("generated").textContent = `Screenshots taken automatically on a fresh Mac, ${captured}${version}.`;

  // ── theme and style pickers ──────────────────────────────────────────────
  const shots = new Map(manifest.bar.map((shot) => [`${shot.theme}--${shot.style}`, shot.file]));
  const themes = new Map(catalog.themes.map((theme) => [theme.name, theme]));
  const styles = new Map(catalog.styles.map((style) => [style.name, style]));
  const fromHash = new URLSearchParams(location.hash.slice(1));
  const state = {
    theme: themes.has(fromHash.get("theme")) ? fromHash.get("theme") : "catppuccin-mocha",
    style: styles.has(fromHash.get("style")) ? fromHash.get("style") : "outlined",
  };

  const chips = [];
  const picker = (container, items, key, label) => {
    for (const item of items) {
      const chip = el("button", { type: "button", className: "chip", title: item.description }, label(item));
      chip.dataset.key = key;
      chip.dataset.name = item.name;
      chip.addEventListener("click", () => {
        state[key] = item.name;
        update(true);
      });
      container.append(chip);
      chips.push(chip);
    }
  };
  picker($("themes"), catalog.themes, "theme", (theme) => [
    el("span", { className: "swatch", ariaHidden: "true" },
      [theme.background, theme.surface, theme.border, theme.foreground, theme.accent].map((color) => {
        const cell = el("i");
        cell.style.background = swatchColor(color);
        return cell;
      })),
    theme.name,
  ]);
  picker($("styles"), catalog.styles, "style", (style) => [style.name]);

  const update = (fromUser) => {
    const theme = themes.get(state.theme);
    const style = styles.get(state.style);
    for (const chip of chips) chip.setAttribute("aria-pressed", String(state[chip.dataset.key] === chip.dataset.name));

    const file = shots.get(`${state.theme}--${state.style}`);
    $("bar").hidden = !file;
    $("screen-empty").hidden = Boolean(file);
    if (file) {
      $("bar").src = file;
      $("bar").alt = `The bar in the ${state.theme} theme with the ${state.style} style`;
    } else {
      $("screen-empty").textContent = `No screenshot of ${state.theme} with ${state.style} yet.`;
    }
    $("picked").textContent = `${theme.description}. ${style.description}.`;
    $("config-theme").textContent = state.theme;
    $("config-style").textContent = state.style;
    wear(theme);
    if (fromUser) history.replaceState(null, "", `#theme=${state.theme}&style=${state.style}`);
  };
  update(false);

  // Warm the cache so switching themes doesn't flash an empty screen.
  window.requestIdleCallback?.(() => manifest.bar.forEach((shot) => (new Image().src = shot.file)));

  // ── widgets ──────────────────────────────────────────────────────────────
  const needs = (requires) => {
    const has = (prefix) => requires.filter((need) => need.startsWith(prefix)).map((need) => need.slice(prefix.length));
    const parts = [];
    for (const min of has("min:")) {
      const [name, version] = min.split("=");
      parts.push(`${name === "aerospace" ? "AeroSpace" : name} ${version} or newer`);
    }
    for (const cmd of has("cmd:")) {
      if (!has("min:").some((min) => min.startsWith(`${cmd}=`))) parts.push(cmd === "hc" ? "Herdr Core (hc)" : `the ${cmd} command`);
    }
    for (const app of has("app:")) parts.push(`${app}.app`);
    if (has("helper:").includes("menu")) parts.push("the menu helper app, for its menus");
    if (has("helper:").includes("wifi")) parts.push("the Wi-Fi helper app, for network names");
    const perms = has("perm:");
    if (perms.length) parts.push(`${perms.join(" and ")} permission${perms.length > 1 ? "s" : ""}`);
    return parts.length ? `Needs ${parts.join(", ")}.` : "Nothing extra.";
  };

  const widgetShots = new Map(manifest.widgets.map((shot) => [shot.name, shot.file]));
  for (const widget of catalog.widgets) {
    const file = widgetShots.get(widget.name);
    $("widget-list").append(
      el("li", { id: `widget-${widget.name}` }, [
        file
          ? el("div", { className: "widget-shot" }, [el("img", { src: file, alt: `The ${widget.name} widget`, loading: "lazy" })])
          : el("p", { className: "widget-shot none", textContent: "No screenshot: it has nothing to show on the capture Mac." }),
        el("div", {}, [
          el("h3", { textContent: widget.name }),
          el("p", { textContent: widget.summary }),
          el("p", { className: "needs", textContent: needs(widget.requires) }),
        ]),
      ])
    );
  }

  // ── menus: one screen, a tab per menu ────────────────────────────────────
  const menuNames = {
    theme: "Theme and style", calendar: "Calendar", "cpu-processes": "Busiest processes",
    "aerospace-help": "AeroSpace shortcuts", "wifi-details": "Wi-Fi details",
  };
  const menus = manifest.menus || [];
  if (menus.length) {
    $("menus").hidden = false;
    const tabs = menus.map((menu, index) => {
      const tab = el("button", { type: "button", role: "tab", id: `tab-${menu.name}`, textContent: menuNames[menu.name] || menu.name });
      tab.setAttribute("aria-controls", "menu-screen");
      tab.addEventListener("click", () => select(index));
      tab.addEventListener("keydown", (event) => {
        const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
        if (!step) return;
        select((index + step + tabs.length) % tabs.length);
        tabs[(index + step + tabs.length) % tabs.length].focus();
      });
      $("menu-tabs").append(tab);
      return tab;
    });
    const select = (index) => {
      tabs.forEach((tab, i) => {
        tab.setAttribute("aria-selected", String(i === index));
        tab.tabIndex = i === index ? 0 : -1;
      });
      const menu = menus[index];
      $("menu").src = menu.file;
      $("menu").alt = `The ${menuNames[menu.name] || menu.name} menu open under the bar`;
      $("menu-screen").setAttribute("aria-labelledby", tabs[index].id);
    };
    select(0);
  }
})();
