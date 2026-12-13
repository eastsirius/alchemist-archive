package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.json
var localeFS embed.FS

// Service 提供后端错误消息的本地化。
type Service struct {
	bundle    *goi18n.Bundle
	def       string
	supported []string
}

// New 创建 i18n 服务。当前仅内置简体中文。
func New(defaultLang string) (*Service, error) {
	if defaultLang == "" {
		defaultLang = "zh-CN"
	}
	bundle := goi18n.NewBundle(language.SimplifiedChinese)
	bundle.RegisterUnmarshalFunc("json", json.Unmarshal)

	raw, err := localeFS.ReadFile("locales/zh-CN.json")
	if err != nil {
		return nil, fmt.Errorf("读取语言包失败: %w", err)
	}
	var messages []*goi18n.Message
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, fmt.Errorf("解析语言包失败: %w", err)
	}
	bundle.AddMessages(language.SimplifiedChinese, messages...)

	return &Service{bundle: bundle, def: defaultLang, supported: []string{"zh-CN"}}, nil
}

// Supported 返回支持的语言列表。
func (s *Service) Supported() []string {
	return append([]string(nil), s.supported...)
}

// Default 返回默认语言。
func (s *Service) Default() string {
	return s.def
}

// Match 从 Accept-Language 中解析出支持的语言。
func (s *Service) Match(acceptLanguage string) string {
	if strings.TrimSpace(acceptLanguage) == "" {
		return s.def
	}
	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil {
		return s.def
	}
	for _, tag := range tags {
		if tag == language.SimplifiedChinese || tag == language.Chinese {
			return "zh-CN"
		}
		base, _ := tag.Base()
		if base.String() == "zh" {
			return "zh-CN"
		}
	}
	return s.def
}

// T 翻译消息。找不到时返回 key 本身。
func (s *Service) T(lang, key string, args ...map[string]any) string {
	if lang == "" {
		lang = s.def
	}
	loc := goi18n.NewLocalizer(s.bundle, lang, s.def)
	cfg := &goi18n.LocalizeConfig{MessageID: key}
	if len(args) > 0 {
		cfg.TemplateData = args[0]
	}
	msg, err := loc.Localize(cfg)
	if err != nil || msg == "" {
		return key
	}
	return msg
}
