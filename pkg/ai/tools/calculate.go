package tools

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
)

// maxExpressionRunes bounds one expression. It is generous for hand-written
// arithmetic (a long column of values is legal) while keeping the recursive
// descent parser's depth bounded.
const maxExpressionRunes = 4096

// calculateDescription is model-facing: it must state the exact syntax, so a
// model can write a valid expression on the first try.
const calculateDescription = "Evaluate one arithmetic expression and return a single number. " +
	"Use it for every calculation instead of doing arithmetic in your head, and pass only the expression — no currency symbols, units, labels, or prose. " +
	"Syntax: numbers 1234, 18_000, 1234.5, .5, 1.5e3 (decimal separator is '.'); " +
	"operators + - * / (× ÷ − are accepted too), power ^ or ** (right-associative), binary modulo mod or % (10 mod 4, 10 % 4); " +
	"unary +, -, and √; grouping with (), [], or {}; constants pi, e, tau; " +
	"functions sqrt, cbrt, abs, sign, floor, ceil, round(x[,digits]), trunc, exp, ln, log(x[,base]), log2, " +
	"sin, cos, tan, asin, acos, atan, atan2(y,x), sinh, cosh, tanh, hypot(x,y), pow(x,y), mod(x,y), " +
	"deg, rad, fact(n), pct(x), min(...), max(...), sum(...), avg(...). " +
	"Angles are radians; log(x) is base 10; pct(15) = 0.15. Whitespace is ignored. " +
	"A percentage must be written as pct(15) or 15/100 because % is modulo, and an expression must not end with an operator."

// calculateTool evaluates arithmetic expressions in a hand-written parser:
// no shell, no external evaluation, no variables.
func calculateTool() *Tool {
	return &Tool{
		name:        Namespace + "calculate",
		description: calculateDescription,
		parameters: schema(map[string]param{
			"expression": {Type: "string", Description: "Expression, e.g. (18000 + 14000) / 52, sqrt(2) * 100, pct(15) * 240, 10 mod 3"},
		}, []string{"expression"}),
		run: func(ctx context.Context, arguments string) (agent.ToolResult, error) {
			var args struct {
				Expression string `json:"expression"`
			}
			if err := decodeArgs(arguments, &args); err != nil {
				return agent.ToolResult{}, err
			}
			value, err := evalArithmetic(args.Expression)
			if err != nil {
				return agent.ToolResult{}, fmt.Errorf("cannot evaluate %q: %w", strings.TrimSpace(args.Expression), err)
			}
			formatted := formatNumber(value)
			return agent.ToolResult{
				Content: formatted,
				Summary: fmt.Sprintf("expression=%s = %s", condenseExpression(args.Expression), formatted),
			}, nil
		},
	}
}

// condenseExpression normalizes whitespace and caps the expression for the
// one-line tool summary shown in the transcript.
func condenseExpression(expression string) string {
	const summaryLimit = 160
	condensed := strings.Join(strings.Fields(expression), " ")
	runes := []rune(condensed)
	if len(runes) <= summaryLimit {
		return condensed
	}
	return string(runes[:summaryLimit-1]) + "…"
}

// formatNumber renders a result without binary-float noise, keeping exact
// integers plain and limiting fractions to 15 significant digits.
func formatNumber(value float64) string {
	if value == 0 {
		return "0"
	}
	if value == math.Trunc(value) && math.Abs(value) <= 1<<53 {
		return strconv.FormatFloat(value, 'f', 0, 64)
	}
	return strconv.FormatFloat(value, 'g', 15, 64)
}

// ---------- lexer ----------

// tokenKind discriminates calculator tokens.
type tokenKind int

const (
	tokenNumber tokenKind = iota
	tokenName
	tokenOperator
	tokenOpen
	tokenClose
	tokenComma
	tokenEnd
)

type token struct {
	kind tokenKind
	text string
	pos  int // 1-based rune position for error messages
}

// tokenize splits the expression into numbers, names, operators, brackets, and
// argument commas. It also normalizes the common typographic operators.
func tokenize(input string) ([]token, error) {
	runes := []rune(input)
	tokens := make([]token, 0, len(runes)/2+1)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case isASCIIDigit(r) || (r == '.' && i+1 < len(runes) && isASCIIDigit(runes[i+1])):
			literal, end, err := scanNumber(runes, i)
			if err != nil {
				return nil, fmt.Errorf("at position %d: %w", i+1, err)
			}
			tokens = append(tokens, token{kind: tokenNumber, text: literal, pos: i + 1})
			i = end
		case unicode.IsLetter(r):
			start := i
			for i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_') {
				i++
			}
			name := strings.ToLower(string(runes[start:i]))
			if alias, ok := nameAliases[name]; ok {
				name = alias
			}
			tokens = append(tokens, token{kind: tokenName, text: name, pos: start + 1})
		case r == '(' || r == '[' || r == '{':
			tokens = append(tokens, token{kind: tokenOpen, text: string(r), pos: i + 1})
			i++
		case r == ')' || r == ']' || r == '}':
			tokens = append(tokens, token{kind: tokenClose, text: string(r), pos: i + 1})
			i++
		case r == ',':
			tokens = append(tokens, token{kind: tokenComma, text: ",", pos: i + 1})
			i++
		case r == '*':
			if i+1 < len(runes) && runes[i+1] == '*' {
				tokens = append(tokens, token{kind: tokenOperator, text: "^", pos: i + 1})
				i += 2
				continue
			}
			tokens = append(tokens, token{kind: tokenOperator, text: "*", pos: i + 1})
			i++
		case r == '+' || r == '-' || r == '/' || r == '%' || r == '^' || r == '√':
			tokens = append(tokens, token{kind: tokenOperator, text: string(r), pos: i + 1})
			i++
		case r == '×' || r == '·' || r == '∗':
			tokens = append(tokens, token{kind: tokenOperator, text: "*", pos: i + 1})
			i++
		case r == '÷':
			tokens = append(tokens, token{kind: tokenOperator, text: "/", pos: i + 1})
			i++
		case r == '−': // U+2212 minus sign
			tokens = append(tokens, token{kind: tokenOperator, text: "-", pos: i + 1})
			i++
		default:
			return nil, fmt.Errorf("at position %d: unsupported character %q", i+1, string(r))
		}
	}
	tokens = append(tokens, token{kind: tokenEnd, pos: len(runes) + 1})
	return tokens, nil
}

// nameAliases maps accepted spellings to the canonical constant/function name.
var nameAliases = map[string]string{
	"π": "pi",
	"τ": "tau",
}

// scanNumber consumes one numeric literal (decimal point, underscores as digit
// separators, optional exponent) and returns the normalized literal.
func scanNumber(runes []rune, start int) (string, int, error) {
	var b strings.Builder
	i := start
	digits := 0
	for i < len(runes) {
		r := runes[i]
		if isASCIIDigit(r) {
			b.WriteRune(r)
			digits++
			i++
			continue
		}
		if r == '_' {
			if digits == 0 || i+1 >= len(runes) || !isASCIIDigit(runes[i+1]) {
				return "", 0, fmt.Errorf("misplaced underscore in a number")
			}
			i++
			continue
		}
		break
	}
	if i < len(runes) && runes[i] == '.' {
		b.WriteByte('.')
		i++
		fraction := 0
		for i < len(runes) {
			r := runes[i]
			if isASCIIDigit(r) {
				b.WriteRune(r)
				fraction++
				i++
				continue
			}
			if r == '_' && fraction > 0 && i+1 < len(runes) && isASCIIDigit(runes[i+1]) {
				i++
				continue
			}
			break
		}
	}
	if i < len(runes) && (runes[i] == 'e' || runes[i] == 'E') {
		j := i + 1
		var sign rune
		if j < len(runes) && (runes[j] == '+' || runes[j] == '-') {
			sign = runes[j]
			j++
		}
		if j < len(runes) && isASCIIDigit(runes[j]) {
			b.WriteByte('e')
			if sign != 0 {
				b.WriteRune(sign)
			}
			for j < len(runes) {
				r := runes[j]
				if isASCIIDigit(r) {
					b.WriteRune(r)
					j++
					continue
				}
				if r == '_' && j+1 < len(runes) && isASCIIDigit(runes[j+1]) {
					j++
					continue
				}
				break
			}
			i = j
		}
	}
	if b.Len() == 0 || (digits == 0 && b.String() == ".") {
		return "", 0, fmt.Errorf("malformed number")
	}
	return b.String(), i, nil
}

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// ---------- parser ----------

// evalArithmetic parses and evaluates one expression.
func evalArithmetic(expression string) (float64, error) {
	trimmed := strings.TrimSpace(expression)
	if trimmed == "" {
		return 0, fmt.Errorf("the expression is empty")
	}
	if len([]rune(trimmed)) > maxExpressionRunes {
		return 0, fmt.Errorf("the expression is longer than %d characters", maxExpressionRunes)
	}
	tokens, err := tokenize(trimmed)
	if err != nil {
		return 0, err
	}
	parser := &arithParser{tokens: tokens}
	value, err := parser.parseExpression()
	if err != nil {
		return 0, err
	}
	if tok := parser.current(); tok.kind != tokenEnd {
		return 0, parser.unexpectedTailError(tok)
	}
	if math.IsNaN(value) {
		return 0, fmt.Errorf("the result is not a real number")
	}
	if math.IsInf(value, 0) {
		return 0, fmt.Errorf("the result is too large to represent as a finite number")
	}
	return value, nil
}

type arithParser struct {
	tokens []token
	pos    int
}

func (p *arithParser) current() token { return p.tokens[p.pos] }

// peek returns the token at the given offset from the current one, clamped to
// the end token.
func (p *arithParser) peek(offset int) token {
	index := p.pos + offset
	if index >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[index]
}

func (p *arithParser) advance() token {
	tok := p.tokens[p.pos]
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

// parseExpression parses sums and differences (lowest precedence).
func (p *arithParser) parseExpression() (float64, error) {
	value, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		tok := p.current()
		if tok.kind != tokenOperator || (tok.text != "+" && tok.text != "-") {
			return value, nil
		}
		p.advance()
		right, err := p.parseTerm()
		if err != nil {
			return 0, err
		}
		if tok.text == "+" {
			value += right
		} else {
			value -= right
		}
	}
}

// parseTerm parses products, quotients, and remainders.
func (p *arithParser) parseTerm() (float64, error) {
	value, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	for {
		tok := p.current()
		if !isProductOperator(tok) {
			return value, nil
		}
		p.advance()
		if tok.text == "%" && !startsValue(p.current()) {
			return 0, fmt.Errorf("at position %d: %% is modulo and must be followed by a number, constant, or bracket; write a percentage as pct(15) or 15/100, and a signed remainder as 10 mod -3", tok.pos)
		}
		right, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		switch tok.text {
		case "*":
			value *= right
		case "/":
			if right == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			value /= right
		default: // "%" or "mod"
			if right == 0 {
				return 0, fmt.Errorf("modulo by zero")
			}
			value = math.Mod(value, right)
		}
	}
}

func isProductOperator(tok token) bool {
	if tok.kind == tokenOperator && (tok.text == "*" || tok.text == "/" || tok.text == "%") {
		return true
	}
	return tok.kind == tokenName && tok.text == "mod"
}

// startsValue reports whether tok can begin an operand.
func startsValue(tok token) bool {
	switch tok.kind {
	case tokenNumber, tokenName, tokenOpen:
		return true
	}
	return false
}

// parseUnary parses unary signs and the square-root prefix.
func (p *arithParser) parseUnary() (float64, error) {
	tok := p.current()
	if tok.kind == tokenOperator {
		switch tok.text {
		case "+", "-", "√":
			p.advance()
			value, err := p.parseUnary()
			if err != nil {
				return 0, err
			}
			switch tok.text {
			case "-":
				return -value, nil
			case "√":
				return squareRoot(value)
			default:
				return value, nil
			}
		}
	}
	return p.parsePower()
}

// parsePower parses right-associative exponentiation.
func (p *arithParser) parsePower() (float64, error) {
	base, err := p.parseValue()
	if err != nil {
		return 0, err
	}
	if tok := p.current(); tok.kind == tokenOperator && tok.text == "^" {
		p.advance()
		exponent, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		return power(base, exponent)
	}
	return base, nil
}

// parseValue parses a number, a constant, a function call, or a bracketed
// group.
func (p *arithParser) parseValue() (float64, error) {
	tok := p.current()
	switch tok.kind {
	case tokenNumber:
		p.advance()
		value, err := strconv.ParseFloat(tok.text, 64)
		if err != nil {
			return 0, fmt.Errorf("at position %d: malformed number %q", tok.pos, tok.text)
		}
		return value, nil
	case tokenOpen:
		p.advance()
		value, err := p.parseExpression()
		if err != nil {
			return 0, err
		}
		if err := p.closeGroup(tok); err != nil {
			return 0, err
		}
		return value, nil
	case tokenName:
		return p.parseName(tok)
	case tokenClose:
		return 0, fmt.Errorf("at position %d: unexpected closing %q", tok.pos, tok.text)
	case tokenComma:
		return 0, fmt.Errorf("at position %d: unexpected ',' outside a function argument list", tok.pos)
	case tokenOperator:
		return 0, fmt.Errorf("at position %d: unexpected operator %q", tok.pos, tok.text)
	case tokenEnd:
		return 0, fmt.Errorf("the expression is incomplete (it may have been truncated): it ends where a number, constant, function call, or closing bracket is expected")
	}
	return 0, fmt.Errorf("at position %d: unexpected %q", tok.pos, tok.text)
}

// parseName parses a constant or a function call.
func (p *arithParser) parseName(name token) (float64, error) {
	if p.peek(1).kind == tokenOpen {
		fn, ok := mathFunctions[name.text]
		if !ok {
			return 0, fmt.Errorf("at position %d: unknown function %q; supported functions: %s", name.pos, name.text, supportedFunctionNames())
		}
		p.advance() // name
		open := p.advance()
		args, err := p.parseArguments(open)
		if err != nil {
			return 0, err
		}
		if err := fn.validateArity(name.text, len(args)); err != nil {
			return 0, err
		}
		value, err := fn.call(args)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", name.text, err)
		}
		return value, nil
	}
	if name.text == "mod" {
		return 0, fmt.Errorf("at position %d: %q is a binary operator or a function, e.g. 10 mod 3 or mod(10, 3)", name.pos, name.text)
	}
	value, ok := mathConstants[name.text]
	if !ok {
		return 0, fmt.Errorf("at position %d: unknown name %q; constants are pi, e, tau and functions are written like sqrt(9)", name.pos, name.text)
	}
	p.advance()
	return value, nil
}

// parseArguments parses the argument list of a function call; the opening
// bracket has already been consumed.
func (p *arithParser) parseArguments(open token) ([]float64, error) {
	if p.current().kind == tokenClose {
		if err := p.closeGroup(open); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if p.current().kind == tokenEnd {
		return nil, fmt.Errorf("missing closing %q for the argument list opened at position %d", matchingClose(open.text), open.pos)
	}
	var args []float64
	for {
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		args = append(args, value)
		tok := p.current()
		switch tok.kind {
		case tokenComma:
			p.advance()
			if p.current().kind == tokenClose {
				return nil, fmt.Errorf("at position %d: trailing comma in the argument list", tok.pos)
			}
		case tokenClose:
			if err := p.closeGroup(open); err != nil {
				return nil, err
			}
			return args, nil
		case tokenEnd:
			return nil, fmt.Errorf("missing closing %q for the argument list opened at position %d", matchingClose(open.text), open.pos)
		default:
			return nil, fmt.Errorf("at position %d: expected ',' or %q after a function argument, got %q", tok.pos, matchingClose(open.text), tok.text)
		}
	}
}

// closeGroup consumes the closing bracket matching open.
func (p *arithParser) closeGroup(open token) error {
	tok := p.current()
	if tok.kind != tokenClose {
		return fmt.Errorf("at position %d: missing closing %q for the %q opened at position %d", tok.pos, matchingClose(open.text), open.text, open.pos)
	}
	if tok.text != matchingClose(open.text) {
		return fmt.Errorf("at position %d: closing %q does not match the %q opened at position %d", tok.pos, tok.text, open.text, open.pos)
	}
	p.advance()
	return nil
}

func matchingClose(open string) string {
	switch open {
	case "(":
		return ")"
	case "[":
		return "]"
	case "{":
		return "}"
	}
	return ")"
}

// unexpectedTailError explains tokens left over after a complete expression.
func (p *arithParser) unexpectedTailError(tok token) error {
	if tok.kind == tokenComma {
		return fmt.Errorf("at position %d: commas separate function arguments; they are not thousands separators, so write 18000 or 18_000", tok.pos)
	}
	if tok.kind == tokenClose {
		return fmt.Errorf("at position %d: unmatched closing %q", tok.pos, tok.text)
	}
	if tok.kind == tokenOperator {
		return fmt.Errorf("at position %d: unexpected operator %q", tok.pos, tok.text)
	}
	return fmt.Errorf("at position %d: missing operator before %q", tok.pos, tok.text)
}

// ---------- operations ----------

// power computes base^exponent and rejects non-real or non-finite results.
func power(base, exponent float64) (float64, error) {
	if base == 0 && exponent < 0 {
		return 0, fmt.Errorf("zero cannot be raised to a negative power")
	}
	result := math.Pow(base, exponent)
	switch {
	case math.IsNaN(result):
		return 0, fmt.Errorf("(%s)^(%s) is not a real number; use cbrt for negative cube roots", formatNumber(base), formatNumber(exponent))
	case math.IsInf(result, 0):
		return 0, fmt.Errorf("(%s)^(%s) is too large to represent as a finite number", formatNumber(base), formatNumber(exponent))
	}
	return result, nil
}

func squareRoot(value float64) (float64, error) {
	if value < 0 {
		return 0, fmt.Errorf("sqrt of the negative number %s is not a real number", formatNumber(value))
	}
	return math.Sqrt(value), nil
}

func naturalLogarithm(value float64) (float64, error) {
	if value <= 0 {
		return 0, fmt.Errorf("ln needs a positive number, got %s", formatNumber(value))
	}
	return math.Log(value), nil
}

func logarithm(value, base float64) (float64, error) {
	if value <= 0 {
		return 0, fmt.Errorf("a logarithm needs a positive number, got %s", formatNumber(value))
	}
	if base <= 0 || base == 1 {
		return 0, fmt.Errorf("a logarithm base must be positive and not 1, got %s", formatNumber(base))
	}
	return math.Log(value) / math.Log(base), nil
}

func signOf(value float64) float64 {
	switch {
	case value < 0:
		return -1
	case value > 0:
		return 1
	}
	return 0
}

// ---------- functions and constants ----------

// mathFunction is one callable function with its accepted argument count.
type mathFunction struct {
	minArgs int
	maxArgs int // -1 means variadic
	call    func(args []float64) (float64, error)
}

func (f mathFunction) validateArity(name string, count int) error {
	if count >= f.minArgs && (f.maxArgs < 0 || count <= f.maxArgs) {
		return nil
	}
	if f.minArgs == f.maxArgs {
		return fmt.Errorf("%s expects exactly %d %s, got %d", name, f.minArgs, argumentNoun(f.minArgs), count)
	}
	if f.maxArgs < 0 {
		return fmt.Errorf("%s expects at least %d %s, got %d", name, f.minArgs, argumentNoun(f.minArgs), count)
	}
	return fmt.Errorf("%s expects %d to %d arguments, got %d", name, f.minArgs, f.maxArgs, count)
}

func argumentNoun(count int) string {
	if count == 1 {
		return "argument"
	}
	return "arguments"
}

func oneArg(fn func(float64) float64) mathFunction {
	return mathFunction{minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		return fn(args[0]), nil
	}}
}

func twoArg(fn func(float64, float64) float64) mathFunction {
	return mathFunction{minArgs: 2, maxArgs: 2, call: func(args []float64) (float64, error) {
		return fn(args[0], args[1]), nil
	}}
}

func variadic(minArgs int, fn func([]float64) (float64, error)) mathFunction {
	return mathFunction{minArgs: minArgs, maxArgs: -1, call: fn}
}

var mathConstants = map[string]float64{
	"pi":  math.Pi,
	"e":   math.E,
	"tau": 2 * math.Pi,
}

var mathFunctions = map[string]mathFunction{
	"abs":   oneArg(math.Abs),
	"sign":  oneArg(signOf),
	"floor": oneArg(math.Floor),
	"ceil":  oneArg(math.Ceil),
	"trunc": oneArg(math.Trunc),
	"exp":   oneArg(math.Exp),
	"cbrt":  oneArg(math.Cbrt),
	"sin":   oneArg(math.Sin),
	"cos":   oneArg(math.Cos),
	"tan":   oneArg(math.Tan),
	"atan":  oneArg(math.Atan),
	"sinh":  oneArg(math.Sinh),
	"cosh":  oneArg(math.Cosh),
	"tanh":  oneArg(math.Tanh),
	"deg":   oneArg(func(x float64) float64 { return x * 180 / math.Pi }),
	"rad":   oneArg(func(x float64) float64 { return x * math.Pi / 180 }),
	"pct":   oneArg(func(x float64) float64 { return x / 100 }),
	"sqrt": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		return squareRoot(args[0])
	}},
	"ln": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		return naturalLogarithm(args[0])
	}},
	"log2": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		return logarithm(args[0], 2)
	}},
	"log": {minArgs: 1, maxArgs: 2, call: func(args []float64) (float64, error) {
		base := 10.0
		if len(args) == 2 {
			base = args[1]
		}
		return logarithm(args[0], base)
	}},
	"round": {minArgs: 1, maxArgs: 2, call: func(args []float64) (float64, error) {
		digits := 0.0
		if len(args) == 2 {
			digits = args[1]
		}
		if math.Trunc(digits) != digits || math.Abs(digits) > 15 {
			return 0, fmt.Errorf("the digit count must be a whole number from -15 to 15, got %s", formatNumber(digits))
		}
		factor := math.Pow(10, digits)
		return math.Round(args[0]*factor) / factor, nil
	}},
	"asin": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		if args[0] < -1 || args[0] > 1 {
			return 0, fmt.Errorf("asin is only defined for numbers from -1 to 1, got %s", formatNumber(args[0]))
		}
		return math.Asin(args[0]), nil
	}},
	"acos": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		if args[0] < -1 || args[0] > 1 {
			return 0, fmt.Errorf("acos is only defined for numbers from -1 to 1, got %s", formatNumber(args[0]))
		}
		return math.Acos(args[0]), nil
	}},
	"atan2": twoArg(math.Atan2),
	"hypot": twoArg(math.Hypot),
	"pow": {minArgs: 2, maxArgs: 2, call: func(args []float64) (float64, error) {
		return power(args[0], args[1])
	}},
	"mod": {minArgs: 2, maxArgs: 2, call: func(args []float64) (float64, error) {
		if args[1] == 0 {
			return 0, fmt.Errorf("modulo by zero")
		}
		return math.Mod(args[0], args[1]), nil
	}},
	"fact": {minArgs: 1, maxArgs: 1, call: func(args []float64) (float64, error) {
		n := args[0]
		if n < 0 || math.Trunc(n) != n || n > 170 {
			return 0, fmt.Errorf("factorial needs a whole number from 0 to 170, got %s", formatNumber(n))
		}
		result := 1.0
		for i := 2.0; i <= n; i++ {
			result *= i
		}
		return result, nil
	}},
	"min": variadic(1, func(args []float64) (float64, error) {
		result := args[0]
		for _, value := range args[1:] {
			result = math.Min(result, value)
		}
		return result, nil
	}),
	"max": variadic(1, func(args []float64) (float64, error) {
		result := args[0]
		for _, value := range args[1:] {
			result = math.Max(result, value)
		}
		return result, nil
	}),
	"sum": variadic(1, func(args []float64) (float64, error) {
		total := 0.0
		for _, value := range args {
			total += value
		}
		return total, nil
	}),
	"avg": variadic(1, func(args []float64) (float64, error) {
		total := 0.0
		for _, value := range args {
			total += value
		}
		return total / float64(len(args)), nil
	}),
}

// supportedFunctionNames lists the callable functions for error messages.
func supportedFunctionNames() string {
	names := make([]string, 0, len(mathFunctions))
	for name := range mathFunctions {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
