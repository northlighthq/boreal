package onboarding

import "time"

const contentFade = 380 * time.Millisecond

func ease(progress float64) float64 {
	return progress * progress * (3 - 2*progress)
}

func clamp01(progress float64) float64 {
	return min(max(progress, 0), 1)
}
