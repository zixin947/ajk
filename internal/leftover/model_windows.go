package leftover

import "math"

// The model is a weighted sum: each fact speaks for or against, and the sum is
// turned into a share between 0 and 1. weights_windows.go has the numbers. They
// began as common sense and were corrected on folders that people and agents
// had really worked in, each judged by two reviewers who did not see the score.

var factNames = [factCount]string{
	"made", "fetch", "unpack", "build", "render", "copying",
	"self:passing", "self:trying", "self:building", "self:bygone", "self:equipment", "self:unpacked", "self:handed", "self:project",
	"above:passing", "above:trying", "above:building", "above:bygone", "above:equipment", "above:unpacked", "above:handed", "above:project",
	"program", "media", "picture", "model", "data", "source", "text", "archive", "office",
	"aged", "twin", "size", "many", "deep", "burst",
	"final", "final-near", "final-inside", "user", "user-inside", "named", "later", "sessions", "quiet", "own", "docs", "needs", "cited", "above-needs", "above-later", "near-needs", "successor", "never", "stay",
}

// likely is the score from which a folder is listed. It is set so that what has
// to stay is not listed, even if leftovers are missed.
const likely = 0.6

func score(x facts) float64 {
	z := bias
	for i, v := range x {
		z += v * weights[i]
	}
	return 1 / (1 + math.Exp(-z))
}
