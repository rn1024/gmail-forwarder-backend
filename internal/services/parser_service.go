package services

import (
	"regexp"
	"strings"
	"unicode"
)

// ParseResult 解析结果
type ParseResult struct {
	Keyword    string `json:"keyword"`
	Target     string `json:"target"`
	IsValid    bool   `json:"is_valid"`
	RawSubject string `json:"raw_subject"`
}

// ParserService 邮件主题解析服务接口
type ParserService interface {
	ParseSubject(subject string) *ParseResult
	ValidateKeyword(keyword string) bool
	ValidateTarget(target string) bool
	NormalizeKeyword(keyword string) string
	NormalizeTarget(target string) string
}

// ParserServiceImpl 邮件主题解析服务实现
type ParserServiceImpl struct {
	// 主要正则表达式：匹配 "关键字 - 目标" 格式
	mainRegex *regexp.Regexp
	// 备用正则表达式：匹配其他可能的分隔符
	altRegexes []*regexp.Regexp
}

// NewParserService 创建解析服务实例
func NewParserService() ParserService {
	// 主要正则：支持中英文关键字和目标，支持多种分隔符
	mainRegex := regexp.MustCompile(`^(?P<keyword>[\w\p{Han}\p{L}]+)\s*[-–—\s]+\s*(?P<target>[\w\p{Han}\p{L}\s@.]+)$`)
	
	// 备用正则表达式
	altRegexes := []*regexp.Regexp{
		// 支持冒号分隔
		regexp.MustCompile(`^(?P<keyword>[\w\p{Han}\p{L}]+)\s*[:：]\s*(?P<target>[\w\p{Han}\p{L}\s@.]+)$`),
		// 支持箭头分隔
		regexp.MustCompile(`^(?P<keyword>[\w\p{Han}\p{L}]+)\s*[>→]\s*(?P<target>[\w\p{Han}\p{L}\s@.]+)$`),
		// 支持括号格式：关键字(目标)
		regexp.MustCompile(`^(?P<keyword>[\w\p{Han}\p{L}]+)\s*[\(（]\s*(?P<target>[\w\p{Han}\p{L}\s@.]+)\s*[\)）]$`),
		// 支持方括号格式：关键字[目标]
		regexp.MustCompile(`^(?P<keyword>[\w\p{Han}\p{L}]+)\s*[\[【]\s*(?P<target>[\w\p{Han}\p{L}\s@.]+)\s*[\]】]$`),
	}
	
	return &ParserServiceImpl{
		mainRegex:  mainRegex,
		altRegexes: altRegexes,
	}
}

// ParseSubject 解析邮件主题
func (p *ParserServiceImpl) ParseSubject(subject string) *ParseResult {
	result := &ParseResult{
		RawSubject: subject,
		IsValid:    false,
	}
	
	// 预处理主题
	cleanSubject := p.preprocessSubject(subject)
	if cleanSubject == "" {
		return result
	}
	
	// 尝试主要正则
	if keyword, target := p.tryRegex(p.mainRegex, cleanSubject); keyword != "" {
		result.Keyword = p.NormalizeKeyword(keyword)
		result.Target = p.NormalizeTarget(target)
		result.IsValid = p.ValidateKeyword(result.Keyword) && p.ValidateTarget(result.Target)
		return result
	}
	
	// 尝试备用正则
	for _, regex := range p.altRegexes {
		if keyword, target := p.tryRegex(regex, cleanSubject); keyword != "" {
			result.Keyword = p.NormalizeKeyword(keyword)
			result.Target = p.NormalizeTarget(target)
			result.IsValid = p.ValidateKeyword(result.Keyword) && p.ValidateTarget(result.Target)
			return result
		}
	}
	
	return result
}

// preprocessSubject 预处理邮件主题
func (p *ParserServiceImpl) preprocessSubject(subject string) string {
	// 移除常见的邮件前缀
	prefixes := []string{"Re:", "RE:", "Fwd:", "FWD:", "回复:", "转发:"}
	for _, prefix := range prefixes {
		subject = strings.TrimPrefix(subject, prefix)
	}
	
	// 移除多余的空白字符
	subject = strings.TrimSpace(subject)
	subject = regexp.MustCompile(`\s+`).ReplaceAllString(subject, " ")
	
	// 移除特殊字符（保留基本的分隔符）
	subject = regexp.MustCompile(`[\r\n\t]`).ReplaceAllString(subject, " ")
	
	return subject
}

// tryRegex 尝试使用正则表达式匹配
func (p *ParserServiceImpl) tryRegex(regex *regexp.Regexp, subject string) (keyword, target string) {
	matches := regex.FindStringSubmatch(subject)
	if len(matches) < 3 {
		return "", ""
	}
	
	// 获取命名组
	names := regex.SubexpNames()
	for i, name := range names {
		if i < len(matches) {
			switch name {
			case "keyword":
				keyword = matches[i]
			case "target":
				target = matches[i]
			}
		}
	}
	
	return keyword, target
}

// ValidateKeyword 验证关键字
func (p *ParserServiceImpl) ValidateKeyword(keyword string) bool {
	if keyword == "" {
		return false
	}
	
	// 长度检查
	if len(keyword) > 100 {
		return false
	}
	
	// 字符检查：只允许字母、数字、中文、下划线
	for _, r := range keyword {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	
	return true
}

// ValidateTarget 验证目标
func (p *ParserServiceImpl) ValidateTarget(target string) bool {
	if target == "" {
		return false
	}
	
	// 长度检查
	if len(target) > 200 {
		return false
	}
	
	// 字符检查：允许字母、数字、中文、空格、@、.
	for _, r := range target {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '@' && r != '.' && r != '_' && r != '-' {
			return false
		}
	}
	
	return true
}

// NormalizeKeyword 标准化关键字
func (p *ParserServiceImpl) NormalizeKeyword(keyword string) string {
	// 移除首尾空格
	keyword = strings.TrimSpace(keyword)
	
	// 转换为小写（保留中文）
	var result strings.Builder
	for _, r := range keyword {
		if unicode.Is(unicode.Han, r) {
			// 中文字符保持不变
			result.WriteRune(r)
		} else {
			// 其他字符转小写
			result.WriteRune(unicode.ToLower(r))
		}
	}
	
	return result.String()
}

// NormalizeTarget 标准化目标
func (p *ParserServiceImpl) NormalizeTarget(target string) string {
	// 移除首尾空格
	target = strings.TrimSpace(target)
	
	// 移除多余的内部空格
	target = regexp.MustCompile(`\s+`).ReplaceAllString(target, " ")
	
	// 如果看起来像邮箱地址，转换为小写
	if strings.Contains(target, "@") {
		target = strings.ToLower(target)
	}
	
	return target
}

// GetSupportedFormats 获取支持的格式说明
func (p *ParserServiceImpl) GetSupportedFormats() []string {
	return []string{
		"关键字 - 目标",
		"关键字-目标",
		"关键字 – 目标",
		"关键字 — 目标",
		"关键字: 目标",
		"关键字：目标",
		"关键字 > 目标",
		"关键字 → 目标",
		"关键字(目标)",
		"关键字（目标）",
		"关键字[目标]",
		"关键字【目标】",
	}
}

// ParseBatch 批量解析邮件主题
func (p *ParserServiceImpl) ParseBatch(subjects []string) []*ParseResult {
	results := make([]*ParseResult, len(subjects))
	for i, subject := range subjects {
		results[i] = p.ParseSubject(subject)
	}
	return results
}

// GetParseStats 获取解析统计
func (p *ParserServiceImpl) GetParseStats(subjects []string) map[string]int {
	stats := map[string]int{
		"total":     len(subjects),
		"valid":     0,
		"invalid":   0,
		"empty":     0,
	}
	
	for _, subject := range subjects {
		if subject == "" {
			stats["empty"]++
			continue
		}
		
		result := p.ParseSubject(subject)
		if result.IsValid {
			stats["valid"]++
		} else {
			stats["invalid"]++
		}
	}
	
	return stats
}