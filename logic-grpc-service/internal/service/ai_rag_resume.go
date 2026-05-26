package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log"
	"path/filepath"
	"strings"

	pdfparser "github.com/cloudwego/eino-ext/components/document/parser/pdf"
	einoparser "github.com/cloudwego/eino/components/document/parser"
	"github.com/cloudwego/eino/schema"
	"logic-grpc-service/internal/model"
)

type ossResumeLoader struct {
	svc    *AIChatService
	parser einoparser.Parser
}

// noopParser 作为兜底解析器，避免扩展解析器在未知类型时直接报错。
type noopParser struct{}

func (noopParser) Parse(_ context.Context, _ io.Reader, _ ...einoparser.Option) ([]*schema.Document, error) {
	return nil, nil
}

type docxTextParser struct{}

// Parse 将 .docx 转换为纯文本 Document，供 RAG 索引使用。
func (docxTextParser) Parse(_ context.Context, reader io.Reader, opts ...einoparser.Option) ([]*schema.Document, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	text := extractDOCXText(data)
	text = normalizeExtractedText(text)
	if text == "" {
		return nil, errors.New("docx parser extracted empty text")
	}

	opt := einoparser.GetCommonOptions(&einoparser.Options{}, opts...)
	meta := map[string]any{
		einoparser.MetaKeySource: opt.URI,
	}
	for k, v := range opt.ExtraMeta {
		meta[k] = v
	}

	return []*schema.Document{{
		Content:  text,
		MetaData: meta,
	}}, nil
}

func newOSSResumeLoader(ctx context.Context, svc *AIChatService) (*ossResumeLoader, error) {
	pdfP, err := pdfparser.NewPDFParser(ctx, &pdfparser.Config{})
	if err != nil {
		return nil, err
	}

	extP, err := einoparser.NewExtParser(ctx, &einoparser.ExtParserConfig{
		Parsers: map[string]einoparser.Parser{
			".pdf":  pdfP,
			".docx": docxTextParser{},
		},
		FallbackParser: noopParser{},
	})
	if err != nil {
		return nil, err
	}

	return &ossResumeLoader{svc: svc, parser: extP}, nil
}

// Load 从 OSS 拉取简历文件，并按扩展名调用对应 parser 提取正文。
func (l *ossResumeLoader) Load(ctx context.Context, objectKey string) ([]*schema.Document, error) {
	if l == nil || l.svc == nil || l.svc.oss == nil || l.parser == nil {
		return nil, nil
	}

	key := strings.TrimSpace(objectKey)
	if key == "" {
		return nil, nil
	}

	data, err := l.svc.oss.GetBytes(key)
	if err != nil || len(data) == 0 {
		return nil, err
	}

	fileName := strings.ToLower(filepath.Base(key))
	docs, err := l.parser.Parse(
		ctx,
		bytes.NewReader(data),
		einoparser.WithURI(fileName),
		einoparser.WithExtraMeta(map[string]any{
			"source_uri": key,
			"file_name":  fileName,
		}),
	)
	if err != nil || len(docs) == 0 {
		return nil, err
	}

	merged := mergeAndNormalizeDocs(docs)
	if merged == "" {
		return nil, nil
	}

	return []*schema.Document{{
		Content: merged,
		MetaData: map[string]any{
			"source_uri": key,
			"file_name":  fileName,
		},
	}}, nil
}

// extractResumeTextForRAG 把一份简历提取为可索引文本。
func (s *AIChatService) extractResumeTextForRAG(ctx context.Context, resume model.Resume) string {
	if s.oss == nil || strings.TrimSpace(resume.ObjectKey) == "" {
		return ""
	}

	loader, err := newOSSResumeLoader(ctx, s)
	if err != nil {
		log.Printf("rag resume loader init failed: resume_id=%d object_key=%s err=%v", resume.ID, resume.ObjectKey, err)
		return ""
	}

	docs, err := loader.Load(ctx, resume.ObjectKey)
	if err != nil || len(docs) == 0 {
		log.Printf("rag resume load failed: resume_id=%d object_key=%s err=%v", resume.ID, resume.ObjectKey, err)
		return ""
	}

	log.Printf("rag resume load ok: resume_id=%d object_key=%s", resume.ID, resume.ObjectKey)
	return docs[0].Content
}

// mergeAndNormalizeDocs 合并多段 Document 内容，并做统一清洗。
func mergeAndNormalizeDocs(docs []*schema.Document) string {
	if len(docs) == 0 {
		return ""
	}

	var parts []string
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		text := normalizeExtractedText(doc.Content)
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// normalizeExtractedText 统一空白字符，降低后续分块与检索噪声。
func normalizeExtractedText(text string) string {
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

// extractDOCXText 从 docx 压缩包中读取 word/document.xml 并提取文本节点。
func extractDOCXText(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}

	var documentXML []byte
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return ""
		}
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		documentXML = buf.Bytes()
		break
	}
	if len(documentXML) == 0 {
		return ""
	}

	type textNode struct {
		Text string `xml:",chardata"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(documentXML))
	var out strings.Builder
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch elem := tok.(type) {
		case xml.StartElement:
			if elem.Name.Local == "t" {
				var node textNode
				if decodeErr := decoder.DecodeElement(&node, &elem); decodeErr == nil {
					out.WriteString(node.Text)
					out.WriteByte(' ')
				}
			}
		}
	}

	text := strings.TrimSpace(out.String())
	log.Printf("rag docx extracted: text_len=%d", len(text))
	return text
}
