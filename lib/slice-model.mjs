export function createSlice(capacity = 4) {
  return {
    capacity, original: [10, 20, ...Array(capacity - 2).fill(0)],
    operations: /** @type {string[]} */ ([]),
    detached: /** @type {number[]|null} */ (null), appended: false,
    action: "Both slice headers point to array A. Each sees two elements. Copying a slice did not copy those elements.",
  };
}

export function appendSlice(state) {
  if (state.appended) return state;
  const operations = [...state.operations, "alias = append(alias, 99)"];
  if (state.capacity === 2) return { ...state, operations, detached: [state.original[0], state.original[1], 99], appended: true,
    action: "Array A is full. append copies the visible elements into a new array B, adds 99, and returns a new header. Only alias is reassigned." };
  const original = [...state.original]; original[2] = 99;
  return { ...state, operations, original, appended: true,
    action: "Array A has room. append writes 99 into A[2] and returns a header of length 3. base still has length 2; its header was not changed." };
}

export function mutateSlice(state) {
  const operations = [...state.operations, "alias[0] = 77"];
  if (state.detached) { const detached = [...state.detached]; detached[0] = 77;
    return { ...state, operations, detached, action: `alias points to array B, so this write changes B only. base still reads ${state.original[0]} from array A.` }; }
  const original = [...state.original]; original[0] = 77;
  return { ...state, operations, original, action: "Both headers point to array A, so alias[0] = 77 is also visible through base[0]." };
}
