package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParserService_ParseSubject(t *testing.T) {
	parser := NewParserService()

	tests := []struct {
		name     string
		subject  string
		expected *ParseResult
	}{
		{
			name:    "valid_dash_format",
			subject: "work - john@example.com",
			expected: &ParseResult{
				Keyword:    "work",
				Target:     "john@example.com",
				IsValid:    true,
				RawSubject: "work - john@example.com",
			},
		},
		{
			name:    "valid_colon_format",
			subject: "urgent: admin@company.com",
			expected: &ParseResult{
				Keyword:    "urgent",
				Target:     "admin@company.com",
				IsValid:    true,
				RawSubject: "urgent: admin@company.com",
			},
		},
		{
			name:    "valid_parentheses_format",
			subject: "project(team@example.com)",
			expected: &ParseResult{
				Keyword:    "project",
				Target:     "team@example.com",
				IsValid:    true,
				RawSubject: "project(team@example.com)",
			},
		},
		{
			name:    "valid_chinese_format",
			subject: "工作 - 张三",
			expected: &ParseResult{
				Keyword:    "工作",
				Target:     "张三",
				IsValid:    true,
				RawSubject: "工作 - 张三",
			},
		},
		{
			name:    "with_email_prefix",
			subject: "Re: work - john@example.com",
			expected: &ParseResult{
				Keyword:    "work",
				Target:     "john@example.com",
				IsValid:    true,
				RawSubject: "Re: work - john@example.com",
			},
		},
		{
			name:    "invalid_format",
			subject: "text#with$special%chars",
			expected: &ParseResult{
				Keyword:    "",
				Target:     "",
				IsValid:    false,
				RawSubject: "text#with$special%chars",
			},
		},
		{
			name:    "empty_subject",
			subject: "",
			expected: &ParseResult{
				Keyword:    "",
				Target:     "",
				IsValid:    false,
				RawSubject: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.ParseSubject(tt.subject)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserService_ValidateKeyword(t *testing.T) {
	parser := NewParserService()

	tests := []struct {
		name     string
		keyword  string
		expected bool
	}{
		{"valid_english", "work", true},
		{"valid_chinese", "工作", true},
		{"valid_with_underscore", "work_project", true},
		{"valid_with_numbers", "project123", true},
		{"empty_keyword", "", false},
		{"too_long", string(make([]rune, 101)), false},
		{"with_special_chars", "work@project", false},
		{"with_spaces", "work project", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.ValidateKeyword(tt.keyword)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserService_ValidateTarget(t *testing.T) {
	parser := NewParserService()

	tests := []struct {
		name     string
		target   string
		expected bool
	}{
		{"valid_email", "john@example.com", true},
		{"valid_name", "John Doe", true},
		{"valid_chinese", "张三", true},
		{"valid_with_underscore", "john_doe", true},
		{"valid_with_dash", "john-doe", true},
		{"empty_target", "", false},
		{"too_long", string(make([]rune, 201)), false},
		{"with_invalid_chars", "john#doe", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.ValidateTarget(tt.target)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserService_NormalizeKeyword(t *testing.T) {
	parser := NewParserService()

	tests := []struct {
		name     string
		keyword  string
		expected string
	}{
		{"lowercase_english", "WORK", "work"},
		{"preserve_chinese", "工作", "工作"},
		{"mixed_case", "WorkProject", "workproject"},
		{"with_spaces", "  work  ", "work"},
		{"mixed_chinese_english", "工作Project", "工作project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.NormalizeKeyword(tt.keyword)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserService_NormalizeTarget(t *testing.T) {
	parser := NewParserService()

	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{"email_lowercase", "John@Example.COM", "john@example.com"},
		{"remove_extra_spaces", "  John   Doe  ", "John Doe"},
		{"normalize_spaces", "John    Doe", "John Doe"},
		{"preserve_non_email", "John Doe", "John Doe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.NormalizeTarget(tt.target)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserService_GetSupportedFormats(t *testing.T) {
	parser := NewParserService()
	formats := parser.(*ParserServiceImpl).GetSupportedFormats()
	
	assert.NotEmpty(t, formats)
	assert.Contains(t, formats, "关键字 - 目标")
	assert.Contains(t, formats, "关键字: 目标")
	assert.Contains(t, formats, "关键字(目标)")
}

func TestParserService_ParseBatch(t *testing.T) {
	parser := NewParserService()
	
	subjects := []string{
		"work - john@example.com",
		"text#with$special%chars",
		"urgent: admin@company.com",
	}
	
	results := parser.(*ParserServiceImpl).ParseBatch(subjects)
	
	assert.Len(t, results, 3)
	assert.True(t, results[0].IsValid)
	assert.False(t, results[1].IsValid)
	assert.True(t, results[2].IsValid)
}

func TestParserService_GetParseStats(t *testing.T) {
	parser := NewParserService()
	
	subjects := []string{
		"work - john@example.com",
		"text#with$special%chars",
		"",
		"urgent: admin@company.com",
	}
	
	stats := parser.(*ParserServiceImpl).GetParseStats(subjects)
	
	assert.Equal(t, 4, stats["total"])
	assert.Equal(t, 2, stats["valid"])
	assert.Equal(t, 1, stats["invalid"])
	assert.Equal(t, 1, stats["empty"])
}

func TestParserServiceImpl_preprocessSubject(t *testing.T) {
	parser := &ParserServiceImpl{}
	
	tests := []struct {
		name     string
		subject  string
		expected string
	}{
		{"remove_re_prefix", "Re: work - john@example.com", "work - john@example.com"},
		{"remove_fwd_prefix", "Fwd: urgent: admin@company.com", "urgent: admin@company.com"},
		{"remove_chinese_prefix", "回复: 工作 - 张三", "工作 - 张三"},
		{"normalize_spaces", "work   -   john@example.com", "work - john@example.com"},
		{"remove_newlines", "work\n-\tjohn@example.com", "work - john@example.com"},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.preprocessSubject(tt.subject)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserServiceImpl_tryRegex(t *testing.T) {
	// 初始化parser
	parser := NewParserService().(*ParserServiceImpl)
	
	tests := []struct {
			name            string
			subject         string
			expectedKeyword string
			expectedTarget  string
		}{
			{"valid_match", "work - john@example.com", "work", "john@example.com"},
			{"no_match", "text#with$special%chars", "", ""},
			{"empty_subject", "", "", ""},
		}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keyword, target := parser.tryRegex(parser.mainRegex, tt.subject)
			assert.Equal(t, tt.expectedKeyword, keyword)
			assert.Equal(t, tt.expectedTarget, target)
		})
	}
}