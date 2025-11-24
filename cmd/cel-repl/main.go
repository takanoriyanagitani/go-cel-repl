package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/chzyer/readline"
	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/repl"
	gorepl "github.com/takanoriyanagitani/go-cel-repl"
)

var (
	expr     = flag.String("expr", "", "CEL expression to evaluate against stdin lines")
	context  = flag.String("context", "", "Path to a JSON file with context variables")
	inputVar = flag.String("input-var", "input", "Name of the variable representing the stdin input in CEL expressions")
)

func main() {
	flag.Parse()

	if *expr != "" {
		err := runChecker()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	} else {
		replMode()
	}
}

func goTypeToCelType(v interface{}) (*cel.Type, bool) {
	switch v.(type) {
	case string:
		return cel.StringType, true
	case int, int32, int64:
		return cel.IntType, true
	case uint, uint32, uint64:
		return cel.UintType, true
	case float32, float64:
		return cel.DoubleType, true
	case bool:
		return cel.BoolType, true
	case []byte:
		return cel.BytesType, true
	default:
		return nil, false
	}
}

func createCheckerEnv() (*cel.Env, map[string]interface{}, error) {
	var envOptions []cel.EnvOption
	var contextVars map[string]interface{}

	envOptions = append(envOptions, cel.Variable(*inputVar, cel.DynType))

	if *context != "" {
		jsonFile, err := os.ReadFile(*context)
		if err != nil {
			return nil, nil, fmt.Errorf("reading context file: %w", err)
		}

		err = json.Unmarshal(jsonFile, &contextVars)
		if err != nil {
			return nil, nil, fmt.Errorf("unmarshaling context file: %w", err)
		}

		for k, v := range contextVars { //nolint:varnamelen
			celType, ok := goTypeToCelType(v)
			if !ok {
				fmt.Fprintf(os.Stderr, "Unsupported type in context for key '%s'\n", k)
				continue
			}
			envOptions = append(envOptions, cel.Variable(k, celType))
		}
	}

	env, err := cel.NewEnv(envOptions...)
	return env, contextVars, err
}

func runChecker() error {
	env, contextVars, err := createCheckerEnv()
	if err != nil {
		return fmt.Errorf("creating CEL environment: %w", err)
	}

	ast, issues := env.Compile(*expr)
	if issues != nil && issues.Err() != nil {
		return fmt.Errorf("compiling expression: %w", issues.Err())
	}

	prg, err := env.Program(ast)
	if err != nil {
		return fmt.Errorf("creating program: %w", err)
	}

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()
		var inputData interface{}
		err := json.Unmarshal([]byte(line), &inputData)
		if err != nil {
			inputData = line
		}

		evalVars := map[string]interface{}{
			*inputVar: inputData,
		}
		for k, v := range contextVars {
			evalVars[k] = v
		}

		out, _, err := prg.Eval(evalVars)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Evaluation error: %v\n", err)
			continue
		}
		fmt.Fprintln(os.Stdout, out) //nolint:errcheck
	}

	return scanner.Err()
}

func replMode() {
	evaluator, err := repl.NewEvaluator()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create evaluator: %v\n", err)
		os.Exit(1)
	}

	ce := gorepl.CelEval{Evaluator: evaluator} //nolint:varnamelen

	rl, err := readline.NewEx(&readline.Config{ //nolint:exhaustruct,varnamelen
		Prompt:      ">> ",
		HistoryFile: "/tmp/cel-repl-history",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create readline: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = rl.Close() }()

	fmt.Fprintln(os.Stdout, "CEL REPL - type 'exit' or press Ctrl+D/Ctrl+C to quit") //nolint:errcheck

	for {
		line, err := rl.Readline()
		if errors.Is(err, readline.ErrInterrupt) || errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
			continue
		}

		input := gorepl.Input(line)

		cmd, err := input.ToCmder()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing input: %v\n", err)
			continue
		}

		status, exit, err := ce.Process(cmd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			continue
		}

		if exit {
			break
		}

		fmt.Fprintln(os.Stdout, status) //nolint:errcheck
	}

	fmt.Fprintln(os.Stdout, "\nGoodbye!") //nolint:errcheck
}
