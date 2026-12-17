- On Android, after the browser had been in the background, everything drawn
  over the candles (drawings, the open position, alerts, the bar countdown,
  calendar flags) could shrink to about a third of its size in the chart's
  top left corner and leave pieces behind as the chart moved. Chrome gives a
  backgrounded tab's canvas back reset, and the layer only set its scale when
  its size changed. It now sets the scale and clears the whole canvas on every
  frame, and redraws as soon as the canvas is given back.
