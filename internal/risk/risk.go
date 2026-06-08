package risk

// Evaluator is the interface for risk evaluation.
type Evaluator interface {
	Evaluate(req Request) Decision
}
