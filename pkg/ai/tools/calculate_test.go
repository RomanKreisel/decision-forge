package tools

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestEvalArithmeticValues(t *testing.T) {
	tests := []struct {
		expression string
		want       float64
	}{
		// Regression: binary + and - were rejected at the top level.
		{"1 + 1", 2},
		{"5 - 3", 2},
		{"5 * 3 - 2", 13},
		{"18000+14000", 32000},
		{"10 - 2 - 3", 5},
		{"8 / 4 / 2", 1},
		{"1 + 1 - 1 + 1", 2},

		// The 52-value column from the bug report sums to this.
		{"18000 + 14000 + 13000 + 13000 + 12500 + 11500 + 11000 + 11000 + 11000 + 11000 + " +
			"10500 + 10500 + 10500 + 10000 + 9500 + 9500 + 9500 + 9000 + 9000 + 9000 + " +
			"9000 + 9000 + 9000 + 8500 + 8000 + 8000 + 7800 + 7500 + 7500 + 7200 + " +
			"7000 + 6500 + 6500 + 6000 + 6000 + 6000 + 5800 + 5800 + 5500 + 5500 + " +
			"5000 + 4500 + 4500 + 4000 + 4000 + 3800 + 3700 + 3700 + 3400 + 3300 + " +
			"3300 + 3000", 411300},

		// Whitespace in every shape, including typographic spaces.
		{"  1 +\n\t2 * 3  ", 7},
		{"1\u00a0+\u00a02", 3},

		// Grouping with each bracket style.
		{"(18000 + 14000 + 13000)", 45000},
		{"[2 * (3 + 4)]", 14},
		{"{4 + 5}", 9},
		{"((2))", 2},

		// Precedence and associativity.
		{"2 + 3 * 4", 14},
		{"(2 + 3) * 4", 20},
		{"2 ^ 3 ^ 2", 512},
		{"10 - 2 ^ 2", 6},
		{"-2 ^ 2", -4},
		{"2 ^ -3", 0.125},
		{"2*-3", -6},
		{"3--2", 5},
		{"+5", 5},

		// Modulo, percent helper, and power aliases.
		{"10 % 4", 2},
		{"10 mod 4", 2},
		{"10 % (2 + 1)", 1},
		{"-10 mod 3", -1},
		{"pct(15) * 240", 36},
		{"pct(50) + pct(10)", 0.6},
		{"10**3", 1000},

		// Typographic operators a model may emit.
		{"2 \u00d7 3", 6},
		{"10 \u00f7 4", 2.5},
		{"5 \u2212 3", 2},
		{"2 \u00b7 3", 6},
		{"\u221a9", 3},

		// Number literals.
		{".5 + .5", 1},
		{"1. + 2", 3},
		{"1_000_000 / 1000", 1000},
		{"1.5e3 + 1", 1501},
		{"1E-2", 0.01},
		{"2.5e-1 * 4", 1},

		// Constants.
		{"pi", math.Pi},
		{"e", math.E},
		{"tau / 2", math.Pi},
		{"2 * pi", 2 * math.Pi},

		// Functions.
		{"sqrt(16)", 4},
		{"cbrt(27)", 3},
		{"abs(-7)", 7},
		{"sign(-3)", -1},
		{"floor(2.9)", 2},
		{"ceil(2.1)", 3},
		{"trunc(-2.9)", -2},
		{"round(2.5)", 3},
		{"round(1.2345, 2)", 1.23},
		{"exp(0)", 1},
		{"ln(e)", 1},
		{"log(1000)", 3},
		{"log(8, 2)", 3},
		{"log2(8)", 3},
		{"sin(0)", 0},
		{"cos(0)", 1},
		{"tan(0)", 0},
		{"asin(1)", math.Pi / 2},
		{"acos(1)", 0},
		{"atan(1)", math.Pi / 4},
		{"atan2(1, 1)", math.Pi / 4},
		{"hypot(3, 4)", 5},
		{"pow(2, 10)", 1024},
		{"mod(10, 4)", 2},
		{"fact(5)", 120},
		{"deg(pi)", 180},
		{"rad(180)", math.Pi},
		{"min(3, 1, 2)", 1},
		{"max(3, 1, 2)", 3},
		{"sum(1, 2, 3, 4)", 10},
		{"avg(1, 2, 3)", 2},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			got, err := evalArithmetic(tt.expression)
			if err != nil {
				t.Fatalf("evalArithmetic(%q) error = %v", tt.expression, err)
			}
			tolerance := 1e-9 * math.Max(1, math.Abs(tt.want))
			if math.Abs(got-tt.want) > tolerance {
				t.Fatalf("evalArithmetic(%q) = %v, want %v", tt.expression, got, tt.want)
			}
		})
	}
}

func TestEvalArithmeticErrors(t *testing.T) {
	tests := []struct {
		expression string
		wantSubstr string
	}{
		{"", "empty"},
		{"   ", "empty"},
		{"1 +", "incomplete"},
		{"* 3", "unexpected operator"},
		{"(1 + 2", "missing closing"},
		{"[1 + 2)", "does not match"},
		{"1 + 2)", "unmatched closing"},
		{"(1 + 2] ", "does not match"},
		{"1 / 0", "division by zero"},
		{"5 % 0", "modulo by zero"},
		{"mod(5, 0)", "modulo by zero"},
		{"sqrt(-4)", "negative number"},
		{"ln(0)", "positive number"},
		{"log(10, 0)", "base must be positive"},
		{"asin(2)", "from -1 to 1"},
		{"acos(-2)", "from -1 to 1"},
		{"fact(2.5)", "whole number"},
		{"fact(200)", "whole number"},
		{"round(1.5, 2.5)", "whole number"},
		{"foo(1)", "unknown function"},
		{"x + 1", "unknown name"},
		{"2 3", "missing operator"},
		{"2(3 + 4)", "missing operator"},
		{"2 pi", "missing operator"},
		{"18,000 + 1", "thousands separators"},
		{"1.2.3", "missing operator"},
		{"15%", "modulo"},
		{"15% + 3", "modulo"},
		{"15% * 200", "modulo"},
		{"10 % -3", "modulo"},
		{"sqrt(1, 2)", "exactly 1 argument"},
		{"min()", "at least 1 argument"},
		{"max(1, 2,)", "trailing comma"},
		{"(-8) ^ 0.5", "not a real number"},
		{"2 & 3", "unsupported character"},
		{"1 + " + strings.Repeat("1+", maxExpressionRunes), "longer than"},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			_, err := evalArithmetic(tt.expression)
			if err == nil {
				t.Fatalf("evalArithmetic(%q) error = nil, want an error containing %q", tt.expression, tt.wantSubstr)
			}
			if !strings.Contains(err.Error(), tt.wantSubstr) {
				t.Fatalf("evalArithmetic(%q) error = %q, want it to contain %q", tt.expression, err.Error(), tt.wantSubstr)
			}
		})
	}
}

func TestCalculateToolResult(t *testing.T) {
	tool := calculateTool()
	if tool.Name() != "decision-forge.calculate" {
		t.Fatalf("tool name = %q", tool.Name())
	}
	arguments, err := json.Marshal(map[string]string{"expression": "  18000 +\n14000 "})
	if err != nil {
		t.Fatal(err)
	}
	result, err := tool.Run(context.Background(), string(arguments))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Content != "32000" {
		t.Fatalf("content = %q, want %q", result.Content, "32000")
	}
	if result.Summary != "expression=18000 + 14000 = 32000" {
		t.Fatalf("summary = %q", result.Summary)
	}
}

func TestCalculateToolFormatsResults(t *testing.T) {
	tool := calculateTool()
	tests := []struct {
		expression string
		want       string
	}{
		{"1 + 1", "2"},
		{"1000 * 411.3", "411300"},
		{"411300 / 52", "7909.61538461538"},
		{"1 / 3", "0.333333333333333"},
		{"0.1 + 0.2", "0.3"},
		{"0 - 0", "0"},
		{"2 ^ 10", "1024"},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			arguments, err := json.Marshal(map[string]string{"expression": tt.expression})
			if err != nil {
				t.Fatal(err)
			}
			result, err := tool.Run(context.Background(), string(arguments))
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if result.Content != tt.want {
				t.Fatalf("content = %q, want %q", result.Content, tt.want)
			}
		})
	}
}

func TestCalculateToolReportsHelpfulErrors(t *testing.T) {
	tool := calculateTool()
	result, err := tool.Run(context.Background(), `{"expression":"18000 +"}`)
	if err == nil {
		t.Fatalf("Run() = %+v, want an error", result)
	}
	for _, want := range []string{"cannot evaluate", "incomplete"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want it to contain %q", err.Error(), want)
		}
	}
}
