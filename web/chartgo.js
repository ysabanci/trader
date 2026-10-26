// ChartGo: the live chart, pointed at the detector's drawing space.
//
// There is no second chart engine here on purpose. ChartGo has to behave
// exactly like the live chart — same timeframes, same drawing tools, same
// indicators, same replay — and the only way to guarantee that is for it to be
// the live chart. A parallel implementation would have started drifting from
// the first change made to either one.
//
// What differs is which drawings are loaded, and this strip: the switches of
// the ICT reading (ict.js), drawn over the chart while ChartGo is open.

import { $, guard } from "./core.js";
import { setChartSpace } from "./chart.js";
import { setICTActive } from "./ict.js";

export const GO_SPACE = "go";

// enterChartGo swaps the chart over to ChartGo's own drawings and shows the
// strip. Nothing about the chart itself changes.
export const enterChartGo = guard(async () => {
  $("#go-bar").hidden = false;
  setICTActive(true);
  await setChartSpace(GO_SPACE);
});

// leaveChartGo puts the chart back on the drawings made by hand.
export const leaveChartGo = guard(async () => {
  $("#go-bar").hidden = true;
  setICTActive(false);
  await setChartSpace("");
});
