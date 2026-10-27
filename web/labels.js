// The chart's labels of one frame, by the box each was written in, so a layer
// whose names come later can keep clear of the ones already there. The chart
// clears it before each repaint; a layer notes every label it writes.

const board = [];

export function clearLabels() {
  board.length = 0;
}

// noteLabel records the box a label was written in, in pane pixels.
export function noteLabel(x0, y0, x1, y1) {
  board.push({ x0, y0, x1, y1 });
}

// labelBoard is this frame's boxes so far; a layer placing its own labels
// adds to it as it goes.
export function labelBoard() {
  return board;
}
