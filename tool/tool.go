// Package tool has a few small tools that a model can call. None of them touches anything outside the process.
package tool

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/big"
	"strings"
	"time"

	"maragu.dev/samsin/llm"
)

// Tool that a model can call.
type Tool struct {
	llm.Tool

	run func(args string) (string, error)
}

// Run the tool with its arguments as JSON text. An error is for the model to read.
func (t Tool) Run(args string) (string, error) {
	return t.run(args)
}

// All the tools, always in the same order.
func All() []Tool {
	return []Tool{
		{
			Tool: llm.Tool{
				Name:        "current_time",
				Description: "Get the current date and time where the person is, with its offset from UTC.",
				Schema:      `{"type":"object","properties":{},"additionalProperties":false}`,
			},
			run: func(args string) (string, error) {
				if err := unmarshal(args, &struct{}{}); err != nil {
					return "", err
				}
				return time.Now().Format("Monday 2006-01-02 15:04:05 -07:00"), nil
			},
		},
		{
			Tool: llm.Tool{
				Name:        "calculate",
				Description: "Calculate with numbers. Takes +, -, *, /, and parentheses.",
				Schema:      `{"type":"object","properties":{"expression":{"type":"string","description":"What to calculate, such as (2 + 3) * 4.5."}},"required":["expression"],"additionalProperties":false}`,
			},
			run: func(args string) (string, error) {
				var a struct {
					Expression *string `json:"expression"`
				}
				if err := unmarshal(args, &a); err != nil {
					return "", err
				}
				if a.Expression == nil {
					return "", errors.New("the argument expression is missing")
				}
				return calculate(*a.Expression)
			},
		},
		{
			Tool: llm.Tool{
				Name:        "list_primes",
				Description: "List every prime number up to a limit, which is at most 100000.",
				Schema:      `{"type":"object","properties":{"up_to":{"type":"integer","description":"The limit."}},"required":["up_to"],"additionalProperties":false}`,
			},
			run: func(args string) (string, error) {
				var a struct {
					UpTo *int `json:"up_to"`
				}
				if err := unmarshal(args, &a); err != nil {
					return "", err
				}
				if a.UpTo == nil {
					return "", errors.New("the argument up_to is missing")
				}
				if *a.UpTo > 100_000 {
					return "", fmt.Errorf("%v is over the limit of 100000", *a.UpTo)
				}
				return listPrimes(*a.UpTo), nil
			},
		},
	}
}

func unmarshal(args string, into any) error {
	if err := json.Unmarshal([]byte(args), into, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("the arguments do not fit the schema: %w", err)
	}
	return nil
}

func calculate(expression string) (string, error) {
	if len(expression) > 1000 {
		return "", errors.New("the expression is over 1000 characters")
	}
	expr, err := parser.ParseExpr(expression)
	// The parser skips comments, so 8//2 would be 8.
	if err != nil || strings.Contains(expression, "//") || strings.Contains(expression, "/*") {
		return "", fmt.Errorf("cannot read %q as an expression", expression)
	}
	result, err := evaluate(expr)
	if err != nil {
		return "", err
	}
	if result.IsInt() {
		return result.Num().String(), nil
	}
	f, _ := result.Float64()
	return fmt.Sprint(f), nil
}

func evaluate(expr ast.Expr) (*big.Rat, error) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return evaluate(e.X)

	case *ast.BasicLit:
		// Only digits and a point, so that no short number stands for a huge one.
		if strings.Trim(e.Value, "0123456789.") != "" || e.Kind != token.INT && e.Kind != token.FLOAT {
			return nil, fmt.Errorf("%v is not a number in digits", e.Value)
		}
		n, ok := new(big.Rat).SetString(e.Value)
		if !ok {
			return nil, fmt.Errorf("%v is not a number in digits", e.Value)
		}
		return n, nil

	case *ast.UnaryExpr:
		x, err := evaluate(e.X)
		if err != nil {
			return nil, err
		}
		switch e.Op {
		case token.ADD:
			return x, nil
		case token.SUB:
			return x.Neg(x), nil
		}
		return nil, fmt.Errorf("%v is not supported", e.Op)

	case *ast.BinaryExpr:
		x, err := evaluate(e.X)
		if err != nil {
			return nil, err
		}
		y, err := evaluate(e.Y)
		if err != nil {
			return nil, err
		}
		switch e.Op {
		case token.ADD:
			return x.Add(x, y), nil
		case token.SUB:
			return x.Sub(x, y), nil
		case token.MUL:
			return x.Mul(x, y), nil
		case token.QUO:
			if y.Sign() == 0 {
				return nil, errors.New("cannot divide by zero")
			}
			return x.Quo(x, y), nil
		}
		return nil, fmt.Errorf("%v is not supported", e.Op)
	}
	return nil, errors.New("only numbers, +, -, *, /, and parentheses are supported")
}

func listPrimes(upTo int) string {
	var b strings.Builder
	composite := make([]bool, max(upTo+1, 0))
	for n := 2; n <= upTo; n++ {
		if composite[n] {
			continue
		}
		fmt.Fprintln(&b, n)
		for m := 2 * n; m <= upTo; m += n {
			composite[m] = true
		}
	}
	return b.String()
}
