// The chart's popup menus (layers, timeframes, a drawing's menu, the layout,
// recent symbols…): one open at a time, closed by a press anywhere outside
// it or by opening another. chart.js and the modules split from it share it.

let open = null;

// holdMenu makes menu, already placed, the open one. The outside listener
// is added on the next turn, so the press that opened the menu does not
// close it again.
export function holdMenu(menu) {
  open = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

function closeOnOutside(ev) {
  if (open && !open.contains(ev.target)) closeMenu();
}

export function closeMenu() {
  open?.remove();
  open = null;
  document.removeEventListener("pointerdown", closeOnOutside, true);
}

// menuOpen is the open menu, if any.
export const menuOpen = () => open;
