package mining

const Difficulty = 4
const MaxTransactions = 2

// RetargetInterval retargets difficulty every N blocks.
const RetargetInterval = 10

// TargetBlockSeconds is the desired seconds between blocks.
const TargetBlockSeconds int64 = 30

var ActiveDifficulty = Difficulty

// Retarget computes a new difficulty given the timestamps of the first and last
// block in the retarget window and the current difficulty.
// Difficulty increases by 1 if blocks are too fast, decreases by 1 if too slow.
// Minimum difficulty is 1.
func Retarget(windowStart, windowEnd int64, current int) int {
	if windowEnd <= windowStart {
		return current
	}
	actual := windowEnd - windowStart
	expected := TargetBlockSeconds * int64(RetargetInterval)
	if actual < expected/2 {
		return current + 1 // blocks too fast — increase difficulty
	}
	if actual > expected*2 && current > 1 {
		return current - 1 // blocks too slow — decrease difficulty
	}
	return current
}
