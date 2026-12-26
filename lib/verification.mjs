export function hasCurrentBuild(entry, sourceHash) {
  return !!entry && entry.built > 0 && entry.failed === 0 && !!sourceHash && entry.sourceHash === sourceHash;
}
