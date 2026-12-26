package messaging

import (
	"hash/fnv"
	"strconv"
	"strings"
)

// Partitions is how many lines our messages stand in. Messages about the same thing
// stand in the same line, one behind the other. Don't change the number while messages
// are waiting, because then one dispute can stand in two lines.
const Partitions = 8

// PartitionOf returns the line for messages about one thing: a number from 0 to
// Partitions-1. Every copy of every program gives the same answer, also tomorrow. It's
// what the broker's own function partition(8, ...) gives.
func PartitionOf(about string) int {
	h := fnv.New32a()
	h.Write([]byte(about))
	return int(h.Sum32() % Partitions)
}

// inPartition returns the subject that a message travels on. The line is its last word,
// so a listener can ask for one line only: "event.disputes.dispute_opened.p2". A message
// that is about nothing in particular stands in no line, and keeps its subject.
func inPartition(subject, about string) string {
	if about == "" {
		return subject
	}
	return line(subject, PartitionOf(about))
}

func line(subject string, number int) string { return subject + ".p" + strconv.Itoa(number) }

// withoutPartition takes the line away again. It leaves ".pass_evidence_on" alone.
func withoutPartition(subject string) string {
	i := strings.LastIndex(subject, ".p")
	if i < 0 {
		return subject
	}
	if _, err := strconv.Atoi(subject[i+2:]); err != nil {
		return subject
	}
	return subject[:i]
}
