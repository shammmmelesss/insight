package api

import (
	"fmt"
	"strconv"
	"strings"
)

// 告警筛选条件的安全构造：
// 用户填写的 WHERE 条件（如 status = 'active' AND region = 'CN'）不再直接拼进 SQL，
// 而是解析为结构化条件后重新渲染 —— 字段名严格校验，字面量一律走绑定参数，
// 从而消除字符串拼接带来的注入面；不支持的语法（OR、子查询、注释、分号）直接拒绝。

// whereOperand 条件操作数：列引用或字面量
type whereOperand struct {
	Column   string      // 列引用（已校验，原样输出）
	Value    interface{} // 字面量（作为绑定参数）
	IsColumn bool
}

// whereCondition 结构化告警筛选条件
type whereCondition struct {
	Field  string
	Op     string // = != <> > < >= <= LIKE NOT LIKE IN NOT IN IS NULL IS NOT NULL
	Values []whereOperand
}

// whereDialect 绑定参数的占位符风格
type whereDialect int

const (
	whereDialectQuestion whereDialect = iota // MySQL / ClickHouse / BigQuery / SQL Server
	whereDialectDollar                       // PostgreSQL
)

type whereTokenKind int

const (
	whereTokenIdent whereTokenKind = iota
	whereTokenString
	whereTokenNumber
	whereTokenOp
	whereTokenComma
	whereTokenLParen
	whereTokenRParen
)

type whereToken struct {
	kind whereTokenKind
	text string
}

// isPostgresFamily 判断是否为 PostgreSQL 系数据源（占位符需用 $1、$2）
func isPostgresFamily(dsType string) bool {
	switch strings.ToLower(dsType) {
	case "postgresql", "postgres":
		return true
	}
	return false
}

func isWhereIdentByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '_', c == '.':
		return true
	case c >= 0x80: // 允许中文等非 ASCII 列名
		return true
	}
	return false
}

// tokenizeWhere 将 WHERE 条件文本切分为 token，字符串中的内容不会参与关键字识别
func tokenizeWhere(raw string) ([]whereToken, error) {
	tokens := make([]whereToken, 0, 16)
	i := 0
	for i < len(raw) {
		c := raw[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '\'':
			i++
			var sb strings.Builder
			closed := false
			for i < len(raw) {
				if raw[i] == '\'' {
					if i+1 < len(raw) && raw[i+1] == '\'' {
						sb.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sb.WriteByte(raw[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("字符串缺少结束引号")
			}
			tokens = append(tokens, whereToken{kind: whereTokenString, text: sb.String()})
		case c == '`' || c == '"':
			return nil, fmt.Errorf("不支持引号包裹的字段名")
		case (c >= '0' && c <= '9') || (c == '-' && i+1 < len(raw) && raw[i+1] >= '0' && raw[i+1] <= '9'):
			start := i
			if c == '-' {
				i++
			}
			for i < len(raw) && ((raw[i] >= '0' && raw[i] <= '9') || raw[i] == '.') {
				i++
			}
			tokens = append(tokens, whereToken{kind: whereTokenNumber, text: raw[start:i]})
		case isWhereIdentByte(c):
			start := i
			for i < len(raw) && isWhereIdentByte(raw[i]) {
				i++
			}
			tokens = append(tokens, whereToken{kind: whereTokenIdent, text: raw[start:i]})
		case c == ',':
			tokens = append(tokens, whereToken{kind: whereTokenComma, text: ","})
			i++
		case c == '(':
			tokens = append(tokens, whereToken{kind: whereTokenLParen, text: "("})
			i++
		case c == ')':
			tokens = append(tokens, whereToken{kind: whereTokenRParen, text: ")"})
			i++
		default:
			two := ""
			if i+1 < len(raw) {
				two = raw[i : i+2]
			}
			switch two {
			case ">=", "<=", "<>", "!=":
				tokens = append(tokens, whereToken{kind: whereTokenOp, text: two})
				i += 2
			default:
				if c == '=' || c == '>' || c == '<' {
					tokens = append(tokens, whereToken{kind: whereTokenOp, text: string(c)})
					i++
				} else {
					return nil, fmt.Errorf("筛选条件包含非法字符 %q", string(c))
				}
			}
		}
	}
	return tokens, nil
}

// parseWhereOperand 解析单个操作数（字符串/数字/布尔/NULL/列引用）
func parseWhereOperand(tokens []whereToken, i int) (whereOperand, int, error) {
	if i >= len(tokens) {
		return whereOperand{}, i, fmt.Errorf("缺少取值")
	}
	tok := tokens[i]
	switch tok.kind {
	case whereTokenString:
		return whereOperand{Value: tok.text}, i + 1, nil
	case whereTokenNumber:
		f, err := strconv.ParseFloat(tok.text, 64)
		if err != nil {
			return whereOperand{}, i, fmt.Errorf("非法的数字: %s", tok.text)
		}
		return whereOperand{Value: f}, i + 1, nil
	case whereTokenIdent:
		switch strings.ToUpper(tok.text) {
		case "NULL":
			return whereOperand{Value: nil}, i + 1, nil
		case "TRUE":
			return whereOperand{Value: true}, i + 1, nil
		case "FALSE":
			return whereOperand{Value: false}, i + 1, nil
		}
		if !isSafeColumnName(tok.text) {
			return whereOperand{}, i, fmt.Errorf("非法的取值: %s", tok.text)
		}
		return whereOperand{Column: tok.text, IsColumn: true}, i + 1, nil
	default:
		return whereOperand{}, i, fmt.Errorf("缺少取值")
	}
}

// parseWhereList 解析 IN / NOT IN 的括号取值列表
func parseWhereList(tokens []whereToken, i int, op string) ([]whereOperand, int, error) {
	if i >= len(tokens) || tokens[i].kind != whereTokenLParen {
		return nil, i, fmt.Errorf("%s 后需要括号包裹的取值列表", op)
	}
	i++
	values := make([]whereOperand, 0, 4)
	for {
		if i >= len(tokens) {
			return nil, i, fmt.Errorf("%s 的取值列表缺少右括号", op)
		}
		if tokens[i].kind == whereTokenRParen {
			i++
			break
		}
		v, next, err := parseWhereOperand(tokens, i)
		if err != nil {
			return nil, i, err
		}
		values = append(values, v)
		i = next
		if i < len(tokens) && tokens[i].kind == whereTokenComma {
			i++
			continue
		}
		if i < len(tokens) && tokens[i].kind == whereTokenRParen {
			i++
			break
		}
		return nil, i, fmt.Errorf("%s 的取值列表格式错误", op)
	}
	if len(values) == 0 {
		return nil, i, fmt.Errorf("%s 的取值列表不能为空", op)
	}
	return values, i, nil
}

// parseWhereCondition 解析单个条件，返回条件与下一个待解析位置
func parseWhereCondition(tokens []whereToken, start int) (whereCondition, int, error) {
	var cond whereCondition
	if start >= len(tokens) || tokens[start].kind != whereTokenIdent {
		return cond, start, fmt.Errorf("条件缺少字段名")
	}
	field := tokens[start].text
	if !isSafeColumnName(field) {
		return cond, start, fmt.Errorf("非法的字段名: %s", field)
	}
	cond.Field = field
	i := start + 1

	// 关键字运算符：IS / IN / NOT IN / LIKE / NOT LIKE
	if i < len(tokens) && tokens[i].kind == whereTokenIdent {
		switch strings.ToUpper(tokens[i].text) {
		case "IS":
			i++
			notNull := false
			if i < len(tokens) && tokens[i].kind == whereTokenIdent && strings.EqualFold(tokens[i].text, "NOT") {
				notNull = true
				i++
			}
			if i >= len(tokens) || tokens[i].kind != whereTokenIdent || !strings.EqualFold(tokens[i].text, "NULL") {
				return cond, start, fmt.Errorf("IS 之后仅支持 NULL 或 NOT NULL")
			}
			i++
			if notNull {
				cond.Op = "IS NOT NULL"
			} else {
				cond.Op = "IS NULL"
			}
			return cond, i, nil
		case "IN":
			values, next, err := parseWhereList(tokens, i+1, "IN")
			if err != nil {
				return cond, start, err
			}
			cond.Op = "IN"
			cond.Values = values
			return cond, next, nil
		case "NOT":
			if i+1 >= len(tokens) || tokens[i+1].kind != whereTokenIdent {
				return cond, start, fmt.Errorf("NOT 之后仅支持 IN 或 LIKE")
			}
			switch strings.ToUpper(tokens[i+1].text) {
			case "IN":
				values, next, err := parseWhereList(tokens, i+2, "NOT IN")
				if err != nil {
					return cond, start, err
				}
				cond.Op = "NOT IN"
				cond.Values = values
				return cond, next, nil
			case "LIKE":
				v, next, err := parseWhereOperand(tokens, i+2)
				if err != nil {
					return cond, start, err
				}
				cond.Op = "NOT LIKE"
				cond.Values = []whereOperand{v}
				return cond, next, nil
			default:
				return cond, start, fmt.Errorf("NOT 之后仅支持 IN 或 LIKE")
			}
		case "LIKE":
			v, next, err := parseWhereOperand(tokens, i+1)
			if err != nil {
				return cond, start, err
			}
			cond.Op = "LIKE"
			cond.Values = []whereOperand{v}
			return cond, next, nil
		default:
			return cond, start, fmt.Errorf("字段 %s 后缺少运算符", field)
		}
	}

	// 符号运算符：= != <> > < >= <=
	if i >= len(tokens) || tokens[i].kind != whereTokenOp {
		return cond, start, fmt.Errorf("字段 %s 后缺少运算符", field)
	}
	cond.Op = tokens[i].text
	v, next, err := parseWhereOperand(tokens, i+1)
	if err != nil {
		return cond, start, err
	}
	cond.Values = []whereOperand{v}
	return cond, next, nil
}

// parseWhereClause 将用户填写的 WHERE 条件解析为结构化条件列表（仅支持 AND 连接）
func parseWhereClause(raw string) ([]whereCondition, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	tokens, err := tokenizeWhere(trimmed)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, nil
	}

	conditions := make([]whereCondition, 0, 4)
	i := 0
	for {
		cond, next, err := parseWhereCondition(tokens, i)
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, cond)
		i = next
		if i >= len(tokens) {
			break
		}
		tok := tokens[i]
		if tok.kind != whereTokenIdent || !strings.EqualFold(tok.text, "AND") {
			return nil, fmt.Errorf("仅支持用 AND 连接的条件，不支持 %q", tok.text)
		}
		i++
		if i >= len(tokens) {
			return nil, fmt.Errorf("AND 后缺少条件")
		}
	}
	return conditions, nil
}

// renderWhereConditions 将结构化条件渲染为 SQL 片段与绑定参数
func renderWhereConditions(conditions []whereCondition, dialect whereDialect) (string, []interface{}) {
	clauses := make([]string, 0, len(conditions))
	args := make([]interface{}, 0, len(conditions))

	placeholder := func() string {
		if dialect == whereDialectDollar {
			return fmt.Sprintf("$%d", len(args)+1)
		}
		return "?"
	}

	operandSQL := func(v whereOperand) string {
		if v.IsColumn {
			return v.Column
		}
		ph := placeholder()
		args = append(args, v.Value)
		return ph
	}

	for _, c := range conditions {
		switch c.Op {
		case "IS NULL", "IS NOT NULL":
			clauses = append(clauses, fmt.Sprintf("%s %s", c.Field, c.Op))
		case "IN", "NOT IN":
			placeholders := make([]string, 0, len(c.Values))
			for _, v := range c.Values {
				placeholders = append(placeholders, operandSQL(v))
			}
			clauses = append(clauses, fmt.Sprintf("%s %s (%s)", c.Field, c.Op, strings.Join(placeholders, ", ")))
		default:
			if len(c.Values) == 0 {
				continue
			}
			clauses = append(clauses, fmt.Sprintf("%s %s %s", c.Field, c.Op, operandSQL(c.Values[0])))
		}
	}
	return strings.Join(clauses, " AND "), args
}

// buildMonitorWhere 解析并渲染告警 WHERE 条件。
// 返回的 SQL 片段不含 WHERE 关键字；参数通过位置绑定传入，不再拼接字面量。
func buildMonitorWhere(whereClause string, dialect whereDialect) (string, []interface{}, error) {
	conditions, err := parseWhereClause(whereClause)
	if err != nil {
		return "", nil, err
	}
	if len(conditions) == 0 {
		return "", nil, nil
	}
	fragment, args := renderWhereConditions(conditions, dialect)
	return fragment, args, nil
}
