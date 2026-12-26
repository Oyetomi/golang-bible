// Split a list of independent checks between processes: `--shard 2/4` keeps
// every fourth item, starting from the second. Without the flag, keep all.
export function parseShard(argv) {
  const at = argv.indexOf("--shard");
  if (at < 0) return null;
  const match = /^(\d+)\/(\d+)$/.exec(argv[at + 1] ?? "");
  const index = Number(match?.[1]);
  const count = Number(match?.[2]);
  if (!match || count < 1 || index < 1 || index > count) {
    throw new Error("--shard must look like 2/4, with the first number between 1 and the second");
  }
  return { index, count };
}

export function takeShard(items, argv) {
  const shard = parseShard(argv);
  return shard ? items.filter((_, i) => i % shard.count === shard.index - 1) : items;
}
