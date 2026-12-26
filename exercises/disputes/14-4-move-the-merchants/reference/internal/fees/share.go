package fees

import "hash/fnv"

// moved says whether a merchant gets the new answer when share percent of the
// merchants do. The same merchant and share always give the same result.
func moved(merchantID string, share int) bool {
	h := fnv.New32a()
	h.Write([]byte(merchantID))
	return int(h.Sum32()%100) < share // a place from 0 to 99 that never changes
}
