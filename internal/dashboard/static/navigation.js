const viewNavigation = (() => {
  const RANGES = {
    "1h": { refreshMs: 30000 },
    "24h": { refreshMs: 30000, bucket: "5 min" },
    "7d": { refreshMs: 60000, bucket: "30 min", showDate: true },
    "30d": { refreshMs: 120000, bucket: "2h", showDate: true },
    "90d": { refreshMs: 300000, bucket: "6h", showDate: true }
  };

  function read(key) {
    try { return JSON.parse(localStorage.getItem("statlite." + key)); }
    catch { return null; }
  }

  function save(target, range) {
    try {
      localStorage.setItem("statlite.view", JSON.stringify(target === null ? { overview: true } : { target }));
      if (target !== null) localStorage.setItem("statlite.range", JSON.stringify(range));
      return true;
    } catch { return false; }
  }

  function resolve(names, location, saved = read("view"), previous = read("range")) {
    const params = new URLSearchParams(location.search);
    const bare = !params.has("target") && !params.has("range");
    const requested = params.get("range") ?? previous;
    const range = typeof requested === "string" && Object.hasOwn(RANGES, requested) ? requested : "1h";
    const overview = location.pathname === "/overview" || (bare && names.length && saved?.overview === true);
    const target = params.get("target") ?? (bare ? saved?.target : "");
    return { overview: Boolean(overview), target: names.includes(target) ? target : names[0] || "", range };
  }

  function dashboardQuery(target, range, search = "") {
    const params = new URLSearchParams(search);
    if (target) params.set("target", target);
    params.set("range", range);
    return "?" + params;
  }

  function dashboardURL(target, range, search) {
    return "/" + dashboardQuery(target, range, search);
  }

  function picker(select, names, selected) {
    select.innerHTML = "";
    function option(value, label) {
      const item = document.createElement("option");
      item.value = value;
      item.textContent = label;
      item.selected = value === selected;
      select.appendChild(item);
      return item;
    }
    option("", "24-Hour Overview");
    select.appendChild(document.createElement("hr"));
    return names.map(name => option(name, name));
  }

  function names() {
    return JSON.parse(document.getElementById("target-select").dataset.targets || "[]") || [];
  }

  function attachHelp() {
    document.querySelectorAll(".help").forEach((button) => {
      button.addEventListener("click", (event) => {
        event.stopPropagation();
        const open = button.classList.toggle("open");
        button.setAttribute("aria-expanded", String(open));
        document.querySelectorAll(".help.open").forEach((item) => {
          if (item !== button) closeHelp(item);
        });
      });
    });

    document.addEventListener("click", () => {
      document.querySelectorAll(".help.open").forEach(closeHelp);
    });

    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        document.querySelectorAll(".help.open").forEach(closeHelp);
      }
    });
  }

  function closeHelp(button) {
    button.classList.remove("open");
    button.setAttribute("aria-expanded", "false");
  }

  return { attachHelp, names, resolve, save, dashboardQuery, dashboardURL, picker, ranges: RANGES };
})();
if (typeof module !== "undefined") module.exports = viewNavigation;
