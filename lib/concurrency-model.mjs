export function createRace(mode = "unsafe") {
  return {
    mode, balance: 1000, owner: /** @type {number|null} */ (null),
    workers: [0, 1].map(() => ({ phase: "read", snapshot: /** @type {number|null} */ (null) })),
    history: ["Two deposits of 100 cents. Starting balance: 1,000. Expected final balance: 1,200."],
  };
}

/** A teaching model of one read-modify-write interleaving, not a runtime trace. */
export function stepRace(state, index) {
  const next = { ...state, workers: state.workers.map((w) => ({ ...w })), history: [...state.history] };
  const worker = next.workers[index];
  const name = index === 0 ? "A" : "B";
  if (worker.phase === "done") return next;
  if (next.mode === "mutex" && next.owner !== null && next.owner !== index) {
    next.history.push(`${name} waits: the other worker owns the mutex. Its read has not happened.`);
  } else if (worker.phase === "read") {
    if (next.mode === "mutex") next.owner = index;
    worker.snapshot = next.balance;
    worker.phase = "write";
    next.history.push(`${name} reads ${next.balance} into its own snapshot${next.mode === "mutex" ? " while holding the mutex" : ""}.`);
  } else {
    next.balance = worker.snapshot + 100;
    worker.phase = "done";
    next.owner = null;
    next.history.push(`${name} writes ${next.balance}${next.mode === "mutex" ? " and unlocks" : ""}.`);
  }
  next.history = next.history.slice(-8);
  return next;
}
