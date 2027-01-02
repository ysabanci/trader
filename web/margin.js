// What a demo's leverage lets it open, as the server has it (internal/demo/margin.go): a
// position ties up its value over the leverage, its margin, and no more opens than the
// demo has margin for. s is what a lot of a symbol is (demo.js's specOf).

// leverOf is how many times its margin a position in s may be worth: what the firm's
// account gives (of, by the instrument before its class), else what the instrument has.
export const leverOf = (of, s) => of?.[s.listed] || of?.[s.market] || s.spec?.leverage || 0;

// marginOf is what lots of it opened at entry tie up, 0 where no margin is asked for.
export const marginOf = (s, lever, entry, lots) => (lever > 0 ? entry * s.contract * s.rate * lots / lever : 0);

// enough says the margin there is carries lots that take lot each, and mostLots how many
// of them it would, to the hundredth.
export const enough = (margin, lot, lots) => lots * lot <= Math.max(0, margin) * (1 + 1e-9);
export const mostLots = (margin, lot) => (lot > 0 ? Math.floor(Math.max(0, margin) / lot * 100 + 1e-6) / 100 : Infinity);
