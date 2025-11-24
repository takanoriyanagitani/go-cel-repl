package repl

import (
	cr "github.com/google/cel-go/repl"
)

type CelEval struct{ *cr.Evaluator }

type Input string

func (i Input) ToCmder() (cr.Cmder, error) {
	return cr.Parse(string(i))
}

func (c CelEval) Process(cmd cr.Cmder) (status string, exit bool, err error) {
	return c.Evaluator.Process(cmd)
}
